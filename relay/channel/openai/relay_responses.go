package openai

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

func OaiResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	// read response body
	var responsesResponse dto.OpenAIResponsesResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	if len(bytes.TrimSpace(responseBody)) == 0 {
		logger.LogInfo(c, "openai responses response body is empty; keeping existing success behavior")
		return &dto.Usage{}, nil
	}
	err = common.Unmarshal(responseBody, &responsesResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if oaiError := responsesResponse.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}
	if len(responsesResponse.Output) == 0 {
		logger.LogInfo(c, "openai responses output is empty; keeping existing success behavior")
	}

	// 写入新的 response body
	service.IOCopyBytesGracefully(c, resp, responseBody)

	// compute usage
	usage := dto.Usage{}
	if responsesResponse.Usage != nil {
		usage.PromptTokens = responsesResponse.Usage.InputTokens
		usage.CompletionTokens = responsesResponse.Usage.OutputTokens
		usage.TotalTokens = responsesResponse.Usage.TotalTokens
		if responsesResponse.Usage.InputTokensDetails != nil {
			usage.PromptTokensDetails.CachedTokens = responsesResponse.Usage.InputTokensDetails.CachedTokens
			usage.PromptTokensDetails.CacheWriteTokens = responsesResponse.Usage.InputTokensDetails.CacheWriteTokens
			usage.PromptTokensDetails.CacheWriteTokensDetails = responsesResponse.Usage.InputTokensDetails.CacheWriteTokensDetails
		}
	}
	// Count actual tool invocations from Output (not tool declarations).
	for _, output := range responsesResponse.Output {
		switch output.Type {
		case dto.BuildInCallWebSearchCall:
			info.CountBillableToolCall(dto.BuildInCallWebSearchCall, "")
		case dto.BuildInCallFileSearchCall:
			info.CountBillableToolCall(dto.BuildInCallFileSearchCall, "")
		case dto.BuildInCallFunctionCall:
			info.CountBillableToolCall(dto.BuildInCallFunctionCall, output.Name)
		}
	}

	imageCounter := &relaycommon.ImageGenerationCallCounter{}
	if !relaycommon.IsNonBillableResponsesStatus(responsesResponse.Status) {
		for i := range responsesResponse.Output {
			idx := i
			imageCounter.Observe(&responsesResponse.Output[i], &idx)
		}
	}
	imageCounter.Commit(info)

	return &usage, nil
}

func OaiResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, "invalid response or response body")
		return nil, types.NewError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse)
	}

	defer service.CloseResponseBodyGracefully(resp)

	var usage = &dto.Usage{}
	var responseTextBuilder strings.Builder
	imageCounter := &relaycommon.ImageGenerationCallCounter{}
	imageCommitted := false
	var streamError *types.NewAPIError
	streamCommitted := false
	eventCount := 0
	eventTypes := make([]string, 0, 20)
	nonEmptyDeltaEvents := 0
	outputItemEvents := 0
	completedEvents := 0
	failedEvents := 0
	failedErrorTypes := make([]string, 0, 5)
	failedErrorCodes := make([]string, 0, 5)
	usagePresent := false
	responseOutputItems := 0
	var pendingStreamData []struct {
		response dto.ResponsesStreamResponse
		data     string
	}

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {

		// 检查当前数据是否包含 completed 状态和 usage 信息
		var streamResponse dto.ResponsesStreamResponse
		eventCount++
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			logger.LogError(c, "failed to unmarshal stream response: "+err.Error())
			sr.Error(err)
			return
		}
		if streamResponse.Type == "response.failed" && streamResponse.Response != nil {
			if oaiError := streamResponse.Response.GetOpenAIError(); oaiError != nil {
				code, _ := oaiError.Code.(string)
				if !streamCommitted && (code == "server_is_overloaded" || code == "slow_down" || code == "server_error") {
					if oaiError.Message == "" {
						oaiError.Message = "OpenAI server is overloaded"
					}
					streamError = types.WithOpenAIError(*oaiError, http.StatusServiceUnavailable)
					sr.Stop(streamError)
					return
				}
			}
		}
		if !streamCommitted && (streamResponse.Type == "response.completed" || streamResponse.Type == "response.done") &&
			streamResponse.Response != nil && len(streamResponse.Response.Output) == 0 && streamResponse.Response.Usage == nil {
			streamError = types.NewOpenAIError(errors.New("empty completed response from OpenAI Responses API"), types.ErrorCodeEmptyResponse, http.StatusInternalServerError)
			sr.Stop(streamError)
			return
		}

		if len(eventTypes) < cap(eventTypes) {
			eventTypes = append(eventTypes, streamResponse.Type)
		}
		if streamResponse.Delta != "" {
			nonEmptyDeltaEvents++
		}
		if streamResponse.Item != nil {
			outputItemEvents++
		}
		switch streamResponse.Type {
		case "response.completed", "response.done":
			completedEvents++
		case "response.failed", "response.incomplete", "response.cancelled", "response.canceled":
			failedEvents++
		}
		if streamResponse.Response != nil {
			responseOutputItems += len(streamResponse.Response.Output)
			if streamResponse.Response.Usage != nil {
				usagePresent = true
			}
			if streamResponse.Type == "response.failed" {
				if oaiError := streamResponse.Response.GetOpenAIError(); oaiError != nil {
					if oaiError.Type != "" && len(failedErrorTypes) < cap(failedErrorTypes) {
						failedErrorTypes = append(failedErrorTypes, oaiError.Type)
					}
					if code, ok := oaiError.Code.(string); ok && code != "" && len(failedErrorCodes) < cap(failedErrorCodes) {
						failedErrorCodes = append(failedErrorCodes, code)
					}
				}
			}
		}

		if !streamCommitted {
			if streamResponse.Type == "" {
				sr.Error(errors.New("empty OpenAI Responses stream event"))
				return
			}
			if streamResponse.Type == "response.created" || streamResponse.Type == "response.in_progress" ||
				streamResponse.Type == "response.queued" || streamResponse.Type == "error" ||
				strings.HasSuffix(streamResponse.Type, ".added") {
				pendingStreamData = append(pendingStreamData, struct {
					response dto.ResponsesStreamResponse
					data     string
				}{response: streamResponse, data: data})
				return
			}
			for _, pending := range pendingStreamData {
				sendResponsesStreamData(c, pending.response, pending.data)
			}
			pendingStreamData = nil
			streamCommitted = true
		}
		sendResponsesStreamData(c, streamResponse, data)
		switch streamResponse.Type {
		case "response.completed", "response.done":
			if streamResponse.Response != nil {
				if streamResponse.Response.Usage != nil {
					if streamResponse.Response.Usage.InputTokens != 0 {
						usage.PromptTokens = streamResponse.Response.Usage.InputTokens
					}
					if streamResponse.Response.Usage.OutputTokens != 0 {
						usage.CompletionTokens = streamResponse.Response.Usage.OutputTokens
					}
					if streamResponse.Response.Usage.TotalTokens != 0 {
						usage.TotalTokens = streamResponse.Response.Usage.TotalTokens
					}
					if streamResponse.Response.Usage.InputTokensDetails != nil {
						usage.PromptTokensDetails.CachedTokens = streamResponse.Response.Usage.InputTokensDetails.CachedTokens
						usage.PromptTokensDetails.CacheWriteTokens = streamResponse.Response.Usage.InputTokensDetails.CacheWriteTokens
						usage.PromptTokensDetails.CacheWriteTokensDetails = streamResponse.Response.Usage.InputTokensDetails.CacheWriteTokensDetails
					}
				}
				if !imageCommitted {
					if relaycommon.IsNonBillableResponsesStatus(streamResponse.Response.Status) {
						imageCounter.Reset()
						imageCounter.Commit(info)
						imageCommitted = true
					} else {
						for i := range streamResponse.Response.Output {
							idx := i
							imageCounter.Observe(&streamResponse.Response.Output[i], &idx)
						}
						imageCounter.Commit(info)
						imageCommitted = true
					}
				}
			} else if !imageCommitted {
				imageCounter.Commit(info)
				imageCommitted = true
			}
		case "response.failed", "response.incomplete", "response.cancelled", "response.canceled":
			if !imageCommitted {
				imageCounter.Reset()
				imageCounter.Commit(info)
				imageCommitted = true
			}
		case "response.output_text.delta":
			// 处理输出文本
			responseTextBuilder.WriteString(streamResponse.Delta)
		case dto.ResponsesOutputTypeItemDone:
			if streamResponse.Item != nil {
				switch streamResponse.Item.Type {
				case dto.BuildInCallWebSearchCall:
					info.CountBillableToolCall(dto.BuildInCallWebSearchCall, "")
				case dto.BuildInCallFileSearchCall:
					info.CountBillableToolCall(dto.BuildInCallFileSearchCall, "")
				case dto.BuildInCallFunctionCall:
					info.CountBillableToolCall(dto.BuildInCallFunctionCall, streamResponse.Item.Name)
				case dto.ResponsesOutputTypeImageGenerationCall:
					if !imageCommitted {
						imageCounter.Observe(streamResponse.Item, streamResponse.OutputIndex)
					}
				}
			}
		}
	})
	logger.LogInfo(c, fmt.Sprintf("responses stream summary: events=%d types=%v non_empty_delta_events=%d output_item_events=%d response_output_items=%d completed_events=%d failed_events=%d failed_error_types=%v failed_error_codes=%v usage_present=%t input_tokens=%d output_tokens=%d total_tokens=%d committed=%t pending_events=%d end_reason=%s", eventCount, eventTypes, nonEmptyDeltaEvents, outputItemEvents, responseOutputItems, completedEvents, failedEvents, failedErrorTypes, failedErrorCodes, usagePresent, usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens, streamCommitted, len(pendingStreamData), info.StreamStatus.Summary()))

	if streamError != nil {
		return nil, streamError
	}
	if !streamCommitted {
		logger.LogInfo(c, "responses stream produced no committed response; keeping existing success behavior")
	}

	if usage.CompletionTokens == 0 {
		// 计算输出文本的 token 数量
		tempStr := responseTextBuilder.String()
		if len(tempStr) > 0 {
			// 非正常结束，使用输出文本的 token 数量
			completionTokens := service.CountTextToken(tempStr, info.UpstreamModelName)
			usage.CompletionTokens = completionTokens
		}
	}

	if usage.PromptTokens == 0 && usage.CompletionTokens != 0 {
		usage.PromptTokens = info.GetEstimatePromptTokens()
	}

	usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens

	return usage, nil
}
