/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import dayjs from 'dayjs'
import { ArrowDown, ArrowUp, Boxes } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  getSuccessRateLevel,
  getSuccessRateTextClass,
  type SuccessRateLevel,
} from '@/features/performance-metrics/lib/format'
import { cn } from '@/lib/utils'

import { duration, percent, throughput } from '../lib/format'
import type {
  ChannelPerformanceBucket,
  ChannelPerformanceRow,
  ChannelPerformanceSort,
  ChannelPerformanceSortKey,
  ManagedGroupPerformance,
} from '../types'

const METRIC_SORT_COLUMNS: { key: ChannelPerformanceSortKey; label: string }[] =
  [
    { key: 'sale_ratio', label: 'Multiplier' },
    { key: 'attempt_count', label: 'Requests' },
    { key: 'success_rate', label: 'Success rate' },
    { key: 'avg_latency_ms', label: 'Latency' },
    { key: 'avg_ttft_ms', label: 'Average TTFT' },
    { key: 'avg_tps', label: 'TPS' },
    { key: 'cache_hit_rate', label: 'Cache hit rate' },
    { key: 'cache_rate', label: 'Cache rate' },
  ]

const SUCCESS_RATE_BAR_CLASS: Record<SuccessRateLevel, string> = {
  excellent: 'bg-emerald-500',
  good: 'bg-emerald-400',
  warning: 'bg-amber-500',
  critical: 'bg-red-500',
  unknown: 'bg-muted-foreground/40',
}

const HEALTH_DOT_CLASS: Record<SuccessRateLevel, string> = {
  excellent: 'bg-emerald-500',
  good: 'bg-emerald-400',
  warning: 'bg-amber-500',
  critical: 'bg-red-500',
  unknown: 'bg-muted-foreground/40',
}

const HEALTH_BADGE_CLASS: Record<SuccessRateLevel, string> = {
  excellent:
    'border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
  good: 'border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
  warning:
    'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300',
  critical: 'border-red-500/25 bg-red-500/10 text-red-700 dark:text-red-300',
  unknown: 'border-border bg-muted text-muted-foreground',
}

const HEALTH_LABEL_KEY: Record<SuccessRateLevel, string> = {
  excellent: 'Healthy',
  good: 'Healthy',
  warning: 'Warning',
  critical: 'Poor',
  unknown: 'No data',
}

function healthLevelOf(group: ManagedGroupPerformance): SuccessRateLevel {
  if (group.attempt_count <= 0) return 'unknown'
  return getSuccessRateLevel(group.success_rate)
}

export function PerformanceList(props: {
  rows: ChannelPerformanceRow[]
  showSupplier: boolean
  sort: ChannelPerformanceSort
  onSortChange: (key: ChannelPerformanceSortKey) => void
}) {
  const { t } = useTranslation()
  const columns = [
    ...(props.showSupplier
      ? [{ key: 'supplier' as const, label: 'Supplier' }]
      : []),
    { key: 'group' as const, label: 'Group' },
    ...METRIC_SORT_COLUMNS,
  ]

  return (
    <div className='space-y-3'>
      <div
        className='flex flex-wrap items-center gap-1.5'
        role='group'
        aria-label={t('Sort')}
      >
        <span className='text-muted-foreground mr-0.5 text-xs'>
          {t('Sort')}
        </span>
        {columns.map((column) => (
          <SortControl
            key={column.key}
            label={t(column.label)}
            columnKey={column.key}
            sort={props.sort}
            onSortChange={props.onSortChange}
          />
        ))}
      </div>
      <div className='space-y-2.5'>
        {props.rows.map((row, index) => (
          <PerformanceCard
            key={`${row.supplierId}:${row.group.binding_id}`}
            row={row}
            rank={index + 1}
            showSupplier={props.showSupplier}
          />
        ))}
      </div>
    </div>
  )
}

function SortControl(props: {
  label: string
  columnKey: ChannelPerformanceSortKey
  sort: ChannelPerformanceSort
  onSortChange: (key: ChannelPerformanceSortKey) => void
}) {
  const { t } = useTranslation()
  const active = props.sort.key === props.columnKey
  const Icon = props.sort.descending ? ArrowDown : ArrowUp
  let direction: 'ascending' | 'descending' | undefined
  if (active) {
    direction = props.sort.descending ? 'descending' : 'ascending'
  }

  return (
    <button
      type='button'
      data-slot='performance-sort-control'
      onClick={() => props.onSortChange(props.columnKey)}
      aria-label={t('Sort by {{column}}', { column: props.label })}
      aria-pressed={active}
      data-direction={direction}
      className={cn(
        'focus-visible:ring-ring inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-xs whitespace-nowrap outline-none transition-colors focus-visible:ring-2',
        active
          ? 'border-primary/40 bg-primary/10 text-primary font-medium'
          : 'text-muted-foreground hover:bg-muted hover:text-foreground border-transparent'
      )}
    >
      {props.label}
      {active ? <Icon className='size-3' aria-hidden='true' /> : null}
    </button>
  )
}

function PerformanceCard(props: {
  row: ChannelPerformanceRow
  rank: number
  showSupplier: boolean
}) {
  const { t } = useTranslation()
  const group = props.row.group
  const level = healthLevelOf(group)
  const hasSamples = group.attempt_count > 0

  return (
    <article
      data-slot='channel-performance-card'
      className='bg-card hover:border-primary/30 flex flex-col gap-4 rounded-xl border p-4 shadow-xs transition-[border-color,box-shadow] hover:shadow-sm lg:flex-row lg:items-center lg:gap-6'
    >
      <div className='flex min-w-0 items-center gap-3 lg:w-60 lg:shrink-0'>
        <div className='bg-muted/50 relative flex size-10 shrink-0 items-center justify-center rounded-xl border'>
          <Boxes className='text-foreground/70 size-5' aria-hidden='true' />
          <span
            className={cn(
              'ring-card absolute -right-0.5 -bottom-0.5 size-2.5 rounded-full ring-2',
              HEALTH_DOT_CLASS[level]
            )}
            aria-hidden='true'
          />
        </div>
        <div className='min-w-0'>
          <div className='flex items-center gap-2'>
            <span
              data-slot='performance-group-name'
              className='truncate text-sm font-semibold'
              title={group.group_name}
            >
              {group.group_name}
            </span>
            <span className='text-muted-foreground font-mono text-[11px]'>
              #{props.rank}
            </span>
          </div>
          <div className='mt-1.5 flex flex-wrap items-center gap-1.5'>
            <Badge variant='secondary' className='font-mono'>
              {group.sale_ratio ? `×${group.sale_ratio}` : '—'}
            </Badge>
            {props.showSupplier ? (
              <Badge
                variant='outline'
                data-slot='performance-supplier-name'
                className='max-w-40 truncate'
              >
                {props.row.supplierName}
              </Badge>
            ) : null}
          </div>
        </div>
      </div>

      <div className='min-w-0 flex-1'>
        {group.series.length > 0 ? (
          <PerformanceBars series={group.series} />
        ) : (
          <div className='text-muted-foreground bg-muted/20 flex h-14 items-center justify-center rounded-lg border border-dashed text-xs'>
            {t('No data')}
          </div>
        )}
        {group.description ? (
          <div
            className='text-muted-foreground mt-2 truncate text-[11px]'
            title={group.description}
          >
            {group.description}
          </div>
        ) : null}
        <div className='text-muted-foreground mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px]'>
          <span className='whitespace-nowrap'>
            {t('Requests')}{' '}
            <span className='text-foreground font-medium tabular-nums'>
              {group.attempt_count.toLocaleString()}
            </span>
          </span>
          <span className='whitespace-nowrap'>
            TTFT{' '}
            <span className='text-foreground font-medium tabular-nums'>
              {duration(group.avg_ttft_ms)}
            </span>
          </span>
          <span className='whitespace-nowrap'>
            {t('Cache hit rate')}{' '}
            <span className='text-foreground font-medium tabular-nums'>
              {percent(group.cache_hit_rate)}
            </span>
          </span>
          <span className='whitespace-nowrap'>
            {t('Cache rate')}{' '}
            <span className='text-foreground font-medium tabular-nums'>
              {percent(group.cache_rate)}
            </span>
          </span>
        </div>
      </div>

      <div className='border-border/60 flex shrink-0 items-center justify-between gap-5 border-t pt-3 sm:justify-start lg:border-t-0 lg:border-l lg:pt-0 lg:pl-5'>
        <Metric
          value={hasSamples ? percent(group.success_rate) : '—'}
          label={t('Success rate')}
          valueClassName={
            hasSamples
              ? getSuccessRateTextClass(group.success_rate)
              : 'text-muted-foreground'
          }
        />
        <Metric value={duration(group.avg_latency_ms)} label={t('Latency')} />
        <Metric value={throughput(group.avg_tps)} label='TPS' />
        <span
          data-slot='performance-health'
          className={cn(
            'inline-flex h-6 shrink-0 items-center rounded-full border px-2.5 text-xs font-medium whitespace-nowrap',
            HEALTH_BADGE_CLASS[level]
          )}
        >
          {t(HEALTH_LABEL_KEY[level])}
        </span>
      </div>
    </article>
  )
}

function Metric(props: {
  value: string
  label: string
  valueClassName?: string
}) {
  return (
    <div className='min-w-14 text-right'>
      <div
        className={cn(
          'font-mono text-lg leading-tight font-semibold tabular-nums',
          props.valueClassName
        )}
      >
        {props.value}
      </div>
      <div className='text-muted-foreground mt-0.5 text-[11px] whitespace-nowrap'>
        {props.label}
      </div>
    </div>
  )
}

function PerformanceBars(props: { series: ChannelPerformanceBucket[] }) {
  const { t } = useTranslation()
  return (
    <div
      className='bg-muted/30 flex h-14 items-end gap-[3px] rounded-lg border p-1.5'
      role='group'
      aria-label={t('Success rate trend')}
    >
      {props.series.map((bucket) => {
        const hasData = bucket.attempt_count > 0
        const height = hasData
          ? Math.min(100, Math.max(8, bucket.success_rate))
          : 8
        return (
          <Tooltip key={bucket.start_ts}>
            <TooltipTrigger
              render={
                <button
                  type='button'
                  className={cn(
                    'focus-visible:ring-ring min-w-0 flex-1 rounded-full outline-none transition-opacity hover:opacity-80 focus-visible:ring-2',
                    SUCCESS_RATE_BAR_CLASS[
                      hasData
                        ? getSuccessRateLevel(bucket.success_rate)
                        : 'unknown'
                    ]
                  )}
                  style={{ height: `${height}%` }}
                  aria-label={`${dayjs.unix(bucket.start_ts).format('MM-DD HH:mm')} · ${percent(bucket.success_rate)}`}
                />
              }
            />
            <TooltipContent>
              <span>{dayjs.unix(bucket.start_ts).format('MM-DD HH:mm')}</span>
              <br />
              <span>
                {t('Requests')}: {bucket.attempt_count}
              </span>
              <br />
              <span>
                {t('Success rate')}: {percent(bucket.success_rate)}
              </span>
              <br />
              <span>
                {t('Average latency')}:{' '}
                {duration(
                  bucket.total_latency_ms && bucket.attempt_count
                    ? bucket.total_latency_ms / bucket.attempt_count
                    : 0
                )}
              </span>
              <br />
              <span>
                {t('Average TTFT')}: {duration(bucket.avg_ttft_ms)}
              </span>
              <br />
              <span>TPS: {throughput(bucket.avg_tps)}</span>
            </TooltipContent>
          </Tooltip>
        )
      })}
    </div>
  )
}
