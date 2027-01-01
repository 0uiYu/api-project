import { useEffect, useEffectEvent, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'

import type { ChannelCostRule as Rule } from '../types'

type Settings = {
  Rules: Rule[]
  Monitor: string
  SyncFailures: number
  Minutes: number
  Warning: number
  Stop: number
  Resume: boolean
  Capacity: number
  Failures: number
  Cooldown: number
}
type Report = {
  settings: Settings
  state: {
    Version: number
    Amount: number
    Checked: number
    Failures: number
    Paused: boolean
    CoolUntil: number
  }
  summary: {
    Calls: number
    Success: number
    Covered: number
    Spend: number
    Revenue: number
    Retry: number
    Latency: number
  }
  history: {
    ID: number
    At: number
    Kind: string
    Delta: number
    Amount: number
  }[]
  attempts: {
    ID: number
    ChannelID: number
    ErrorCode: string
    ReportedCost: number | null
    RequestID: string
    Attempt: number
    Status: number
    Model: string
    Cost: number | null
    State: string
    Input: number
    Output: number
    Snapshot: string
    ProviderID: string
  }[]
}
const usd = (n: number) => `$${Number(n.toFixed(9))}`
export function ChannelBusiness({
  id,
  name,
  close,
}: {
  id: number
  name: string
  close: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [discard, setDiscard] = useState(false)
  const [review, setReview] = useState<number>()
  const [verified, setVerified] = useState('')
  const url = `/api/channel/${id}/business`
  const [data, setData] = useState<Report>()
  const [cfg, set] = useState<Settings>()
  const [tab, choose] = useState(0)
  const [credit, amount] = useState('')
  const [reset, toggle] = useState(false)
  const [busy, wait] = useState(false)
  const [ref, search] = useState('')
  const [error, fail] = useState('')
  const [dirty, change] = useState(false)
  async function run(action = 'load', value?: number) {
    wait(true)
    fail('')
    try {
      if (action.startsWith('review/') || action === 'sync') {
        const res = await api.post(`${url}/${action}`, {
          Amount: value,
          Resolve: data?.attempts?.some(
            (a) => a.ID === review && a.State === 'disputed'
          ),
        })
        if (!res.data.success) throw new Error(res.data.message)
      }
      const result =
        action === 'save'
          ? await api.put(url, {
              Version: data?.state.Version,
              Config: cfg && {
                ...cfg,
                Rules: cfg.Rules.map((rule) => ({
                  ...rule,
                  rowKey: undefined,
                })),
              },
              Credit: credit === '' ? null : Number(credit),
              Reset: reset,
            })
          : await api.get(url, { params: { request: ref } })
      if (!result.data.success) throw new Error(result.data.message)
      const next: Report = result.data.data
      setData(next)
      set({
        ...next.settings,
        Rules: (next.settings.Rules ?? []).map((rule) => ({
          ...rule,
          rowKey: String(++ruleSequence),
        })),
      })
      change(false)
      amount('')
      toggle(false)
      if (action === 'save') toast.success(t('Settings saved'))
    } catch (e) {
      fail(e instanceof Error ? e.message : t('Request failed'))
    } finally {
      wait(false)
    }
  }
  const load = useEffectEvent(() => {
    void run()
  })
  useEffect(() => {
    load()
  }, [id])
  const patch = (v: Partial<Settings>) => {
    if (cfg) {
      set({ ...cfg, ...v })
      change(true)
    }
  }
  const st = data?.state,
    s = data?.summary
  const covered = s && s.Calls > 0 && s.Calls === s.Covered
  const closeSafe = () => {
    if (busy) return
    if (dirty) setDiscard(true)
    else close()
  }
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v) closeSafe()
      }}
    >
      <DialogContent
        className='max-h-[90vh] overflow-y-auto sm:max-w-3xl'
        onClick={(e) => e.stopPropagation()}
      >
        <DialogHeader>
          <DialogTitle>
            {name} · {t('Channel operations')}
          </DialogTitle>
          <DialogDescription>
            {t('Cost rules do not change customer billing. Amounts in USD.')}
          </DialogDescription>
        </DialogHeader>
        {error && (
          <p role='alert' className='text-destructive'>
            {error}
          </p>
        )}
        {busy && <p>{t('Working…')}</p>}
        {cfg && st && s && (
          <>
            <div className='bg-muted flex flex-wrap gap-1 rounded-lg p-1'>
              {[t('Costs'), t('Balance & routing'), t('Reconciliation')].map(
                (title, k) => (
                  <Button
                    key={title}
                    variant={tab === k ? 'outline' : 'ghost'}
                    size='sm'
                    onClick={() => choose(k)}
                  >
                    {title}
                  </Button>
                )
              )}
            </div>
            <fieldset disabled={busy} className='grid min-w-0 gap-4 text-sm'>
              {tab === 0 && (
                <ChannelCosts
                  rules={cfg.Rules}
                  onChange={(Rules) => patch({ Rules })}
                />
              )}
              {tab === 1 && (
                <>
                  <div className='rounded-lg border p-3'>
                    {st.Paused && t('Paused')}
                    {!st.Paused &&
                      (st.CoolUntil > Date.now() / 1000
                        ? t('Cooling')
                        : t('No pause'))}{' '}
                    ·{' '}
                    {st.Checked
                      ? `${usd(st.Amount)} · ${new Date(
                          st.Checked * 1000
                        ).toLocaleString(locale)}`
                      : t('No balance')}{' '}
                    · {t('Sync failures')} {st.Failures}{' '}
                    {st.Failures > 0 && t('Balance may be stale')}
                  </div>
                  <NativeSelect
                    aria-label={t('Balance monitoring')}
                    value={cfg.Monitor}
                    onChange={(e) => {
                      patch({ Monitor: e.target.value })
                      amount('')
                    }}
                  >
                    <option value=''>{t('Legacy monitoring')}</option>
                    <option value='api'>{t('Automatic sync')}</option>
                    <option value='manual'>
                      {t('Manual credit and estimate')}
                    </option>
                  </NativeSelect>
                  <div className='grid grid-cols-2 gap-3'>
                    {cfg.Monitor === 'manual' && (
                      <label>
                        {t('Add credit (USD)')}
                        <Input
                          type='number'
                          min={0}
                          value={credit}
                          onChange={(e) => {
                            amount(e.target.value)
                            change(true)
                          }}
                        />
                      </label>
                    )}
                    {(
                      [
                        'Minutes',
                        'Warning',
                        'Stop',
                        'Capacity',
                        'Failures',
                        'Cooldown',
                        'SyncFailures',
                      ] as const
                    ).map((k, i) =>
                      (i === 6 && cfg.Monitor !== 'api') ||
                      (i < 3 &&
                        (!cfg.Monitor ||
                          (i === 0 && cfg.Monitor !== 'api'))) ? null : (
                        <label key={k}>
                          {
                            [
                              t('Sync minutes'),
                              t('Warning USD'),
                              t('Stop USD'),
                              t('Concurrency (0 unlimited)'),
                              t('Failure threshold'),
                              t('Cooldown seconds'),
                              t('Sync failure alert threshold'),
                            ][i]
                          }
                          <Input
                            type='number'
                            min={0}
                            value={cfg[k]}
                            onChange={(e) =>
                              patch({ [k]: Number(e.target.value) })
                            }
                          />
                        </label>
                      )
                    )}
                  </div>
                  <label>
                    <Checkbox
                      checked={cfg.Resume}
                      onCheckedChange={(v) => patch({ Resume: v })}
                    />{' '}
                    {t('Resume after balance recovery')}
                  </label>
                  <label>
                    <Checkbox
                      checked={reset}
                      onCheckedChange={(v) => {
                        toggle(v)
                        change(true)
                      }}
                    />{' '}
                    {t('Clear cooldown and recheck pause on save')}
                  </label>
                  {cfg.Monitor === 'api' && (
                    <Button
                      variant='outline'
                      disabled={dirty}
                      onClick={() => run('sync')}
                    >
                      {t('Sync now')}
                    </Button>
                  )}
                  {data.history?.map((h) => (
                    <div
                      key={h.ID}
                      className='flex justify-between border-b pb-1'
                    >
                      <span>
                        {new Date(h.At * 1000).toLocaleString(locale)} ·{' '}
                        {h.Kind}
                      </span>
                      <span>
                        {usd(h.Delta)} → {usd(h.Amount)}
                      </span>
                    </div>
                  ))}
                </>
              )}

              {tab === 2 && (
                <>
                  <div className='text-muted-foreground'>
                    {t('Last 24h · per attempt, unknown amounts excluded')}
                  </div>
                  <div className='grid grid-cols-2 gap-2 sm:grid-cols-4'>
                    {[
                      [t('HTTP success'), `${s.Success}/${s.Calls}`],
                      [t('Headers'), `${Math.round(s.Latency)} ms`],
                      [t('Coverage'), `${s.Covered}/${s.Calls}`],
                      [t('Known costs'), usd(s.Spend)],
                      [t('Retry costs'), usd(s.Retry)],
                      [
                        t('Gross profit'),
                        covered ? usd(s.Revenue - s.Spend) : '—',
                      ],
                      [
                        t('Margin'),
                        covered && s.Revenue
                          ? `${((1 - s.Spend / s.Revenue) * 100).toFixed(2)}%`
                          : '—',
                      ],
                      [
                        t('Days left'),
                        covered && s.Spend && st.Checked
                          ? `${(Math.max(st.Amount, 0) / s.Spend).toFixed(1)} d`
                          : '—',
                      ],
                    ].map(([k, v]) => (
                      <div className='bg-muted rounded-lg p-3' key={k}>
                        <small>{k}</small>
                        <div className='font-semibold tabular-nums'>{v}</div>
                      </div>
                    ))}
                  </div>
                  <div className='flex gap-2'>
                    <Input
                      value={ref}
                      placeholder={t('Request ID · latest 50')}
                      onChange={(e) => search(e.target.value)}
                    />
                    <Button disabled={dirty} onClick={() => run()}>
                      {t('Search')}
                    </Button>
                  </div>
                  {data.attempts?.map((a) => (
                    <details
                      key={a.ID}
                      className='min-w-0 rounded-lg border p-3'
                    >
                      <summary className='cursor-pointer break-all'>
                        #{a.Attempt} · {t('Channel')} {a.ChannelID} · {a.Model}{' '}
                        · {a.ErrorCode || `HTTP ${a.Status}`} · {a.State} ·{' '}
                        {a.Cost == null ? '—' : usd(a.Cost)}
                      </summary>
                      <div className='my-2 break-all'>
                        {a.RequestID} / {a.ProviderID} · {a.Input} → {a.Output}{' '}
                        tokens
                      </div>
                      <code className='block text-xs break-all'>
                        {a.Snapshot}
                      </code>
                      {a.State === 'disputed' && (
                        <p role='alert'>
                          {t(
                            'Cost mismatch. Confirm again to replace the estimate.'
                          )}
                        </p>
                      )}
                      {a.ChannelID === id &&
                        ['pending', 'calculated', 'disputed'].includes(
                          a.State
                        ) && (
                          <Button
                            variant='outline'
                            disabled={dirty}
                            onClick={() => {
                              setReview(a.ID)
                              setVerified(String(a.ReportedCost ?? ''))
                            }}
                          >
                            {t('Confirm cost')}
                          </Button>
                        )}
                    </details>
                  ))}
                </>
              )}
            </fieldset>
            <div className='flex justify-end gap-2'>
              <Button variant='ghost' onClick={closeSafe}>
                {t('Close')}
              </Button>
              <Button disabled={!dirty || busy} onClick={() => run('save')}>
                {t('Save settings')}
              </Button>
            </div>
          </>
        )}
        <ConfirmDialog
          open={discard}
          onOpenChange={setDiscard}
          title={t('Discard unsaved changes?')}
          desc={name}
          handleConfirm={close}
          destructive
        />
        <ConfirmDialog
          open={review !== undefined}
          onOpenChange={(v) => {
            if (!v) setReview(undefined)
          }}
          title={t('Confirm cost')}
          desc={t(
            'Verified cost in USD. Zero confirms no charge. Final action.'
          )}
          disabled={
            !verified.trim() ||
            !Number.isFinite(Number(verified)) ||
            Number(verified) < 0 ||
            Number(verified) > 1e9
          }
          handleConfirm={() => {
            if (review !== undefined) {
              void run(`review/${review}`, Number(verified))
              setReview(undefined)
            }
          }}
        >
          <Input
            aria-label={t('Verified USD')}
            type='number'
            min={0}
            step='any'
            value={verified}
            onChange={(e) => setVerified(e.target.value)}
          />
        </ConfirmDialog>
      </DialogContent>
    </Dialog>
  )
}

let ruleSequence = 0
export function ChannelCosts({
  rules,
  onChange,
}: {
  rules: Rule[]
  onChange: (rules: Rule[]) => void
}) {
  const { t } = useTranslation()
  const cfg = { Rules: rules }
  const patch = ({ Rules }: { Rules: Rule[] }) => onChange(Rules)
  const update = (i: number, v: Partial<Rule>) =>
    patch({ Rules: cfg.Rules.map((r, k) => (k === i ? { ...r, ...v } : r)) })

  return (
    <>
      <p>
        {t(
          'Blank model sets the default. Model rules override it. Prices per million tokens. Missing cache prices are unknown.'
        )}
      </p>
      {!cfg.Rules.length && (
        <p className='text-muted-foreground'>
          {t('Using environment fallback. Missing costs stay pending.')}
        </p>
      )}
      {cfg.Rules.map((r, i) => (
        <div key={r.rowKey} className='grid gap-3 rounded-xl border p-4'>
          <div className='flex flex-wrap gap-2'>
            <Input
              className='min-w-40 flex-1'
              placeholder={t('Default / upstream model')}
              value={r.Model}
              onChange={(e) => update(i, { Model: e.target.value })}
            />
            <NativeSelect
              aria-label={t('Cost mode')}
              value={r.Mode}
              onChange={(e) => update(i, { Mode: e.target.value })}
            >
              {Object.entries({
                official: t('Official reference'),
                factor: t('Reference × factor'),
                tokens: t('Token prices'),
                call: t('Per call'),
              }).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </NativeSelect>
            <Button
              variant='ghost'
              onClick={() =>
                patch({
                  Rules: cfg.Rules.filter((_, k) => k !== i),
                })
              }
            >
              {t('Remove')}
            </Button>
          </div>
          <div className='grid grid-cols-2 gap-3 sm:grid-cols-4'>
            {['tokens', 'call'].includes(r.Mode) && (
              <label>
                {t('Currency')}
                <NativeSelect
                  className='w-full'
                  value={r.Currency}
                  onChange={(e) =>
                    update(i, {
                      Currency: e.target.value,
                      FX: e.target.value === 'USD' ? 1 : 0,
                    })
                  }
                >
                  <option>USD</option>
                  <option>CNY</option>
                </NativeSelect>
              </label>
            )}
            {Object.entries({
              ...(
                {
                  tokens: {
                    Input: t('Input'),
                    Output: t('Output'),
                    Read: t('Cache read'),
                    Write: t('Cache write'),
                  },
                  call: { Fixed: t('Per call') },
                  factor: { Factor: t('Factor') },
                } as Record<string, Record<string, string>>
              )[r.Mode],
              ...(r.Currency === 'CNY' && ['tokens', 'call'].includes(r.Mode)
                ? { FX: t('CNY / USD') }
                : {}),
            }).map(([k, v]) => (
              <label key={k}>
                {v}
                <Input
                  type='number'
                  min={0}
                  step='any'
                  value={r[k as keyof Rule] ?? ''}
                  onChange={(e) =>
                    update(i, {
                      [k]:
                        e.target.value === ''
                          ? undefined
                          : Number(e.target.value),
                    })
                  }
                />
              </label>
            ))}
          </div>
        </div>
      ))}
      <Button
        variant='outline'
        onClick={() =>
          patch({
            Rules: [
              ...cfg.Rules,
              {
                Model: '',
                rowKey: String(++ruleSequence),
                Mode: 'official',
                Currency: 'USD',
                FX: 1,
              },
            ],
          })
        }
      >
        {t('Add cost rule')}
      </Button>
    </>
  )
}
