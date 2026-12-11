<script lang="ts">
  import { onMount } from 'svelte'
  import * as api from '../wailsjs/go/main/App.js'
  import { EventsOn, OnFileDrop, OnFileDropOff } from '../wailsjs/runtime/runtime.js'

  let env = $state<any>({ ok: false })
  let rules = $state<any>({ available: false })
  let jobs = $state<any[]>([])
  let selectedId = $state<string | null>(null)
  let frames = $state<Record<string, any>>({})
  let frameBusy = $state<Record<string, boolean>>({})
  let scanBusy = $state<Record<string, boolean>>({})
  let kfScanned = $state<Record<string, boolean>>({})
  let frameErr = $state<Record<string, string>>({})
  let audioStats = $state<Record<string, any>>({})
  let audioBusy = $state<Record<string, boolean>>({})
  let audioErr = $state<Record<string, string>>({})
  let infos = $state<Record<string, any>>({})
  let frameProgress = $state<Record<string, { pct: number; stage: string }>>({})
  let reports = $state<Record<string, any>>({})
  let validating = $state<Record<string, boolean>>({})
  let toast = $state('')
  let toastTimer: ReturnType<typeof setTimeout> | undefined
  let appVersion = $state('')
  let updateState = $state<any>(null)
  let updateBusy = $state(false)
  let updateProgress = $state<{ done: number; total: number }>({ done: 0, total: 0 })
  let updateDownloaded = $state(false)

  let clipJob = $state<any>(null)
  let clipStart = $state('00:00:00')
  let clipEnd = $state('')
  let clipSourceDuration = $state(0)
  let clipErr = $state('')
  let clipBusy = $state(false)
  let clipWindowSec = $derived(clipWindow())

  let settings = $state<any>({
    bitrateKbps: 4000,
    crf: 0,
    preset: 'medium',
    maxHeight: 0,
    hdrMode: 'tonemap',
    encoder: '',
    audioMode: 'auto',
    audioBitrateKbps: 160,
    sampleRate: 0,
    outputDir: '',
    nameTemplate: '{name}_h264.mp4',
    concurrency: 1,
  })

  let tcOpen = $state(false)
  let tcJob = $state<any>(null)
  let tcBusy = $state(false)
  let tcErr = $state('')
  let aacOpen = $state(false)
  let aacJob = $state<any>(null)
  let aacBusy = $state(false)
  let aacErr = $state('')

  let busy = $derived(jobs.some((j) => j.status === 'running'))
  let selected = $derived(jobs.find((j) => j.id === selectedId) ?? null)
  let selPath = $derived(selected ? selected.inputPath : '')
  let selInfo = $derived(selPath ? (infos[selPath] ?? selected?.info ?? null) : null)
  let selFrames = $derived(selPath ? frames[selPath] : null)
  let selAudio = $derived(selPath ? audioStats[selPath] : null)
  let selReport = $derived(selPath ? reports[selPath] : null)
  let doneCount = $derived(jobs.filter((j) => j.status === 'done').length)
  let failCount = $derived(jobs.filter((j) => j.status === 'failed').length)
  let updatePct = $derived(
    updateProgress.total > 0
      ? Math.min(100, Math.round((updateProgress.done / updateProgress.total) * 100))
      : 0
  )

  onMount(() => {
    loadEnv()
    loadSettings()
    loadJobs()
    loadRules()
    const off1 = EventsOn('job:update', (data: any) => upsert(data))
    const off2 = EventsOn('batch:done', () => loadJobs())
    const off3 = EventsOn('update:available', (res: any) => (updateState = res))
    const off4 = EventsOn('update:progress', (p: any) => (updateProgress = p))
    const off5 = EventsOn('frame:progress', (p: any) => {
      if (p?.path) frameProgress[p.path] = { pct: p.pct ?? 0, stage: p.stage ?? '检测中' }
    })
    api
      .GetAppVersion()
      .then((v: string) => (appVersion = v))
      .catch(() => {})
    OnFileDrop((_x: number, _y: number, paths: string[]) => dropFiles(paths), false)
    return () => {
      off1()
      off2()
      off3()
      off4()
      off5()
      OnFileDropOff()
    }
  })

  function notify(msg: string) {
    toast = msg
    if (toastTimer) clearTimeout(toastTimer)
    toastTimer = setTimeout(() => (toast = ''), 4000)
  }

  function errText(e: any): string {
    return e?.message ?? String(e)
  }

  async function loadEnv() {
    try {
      env = await api.GetEnv()
      if (env?.title) document.title = env.title
    } catch (e) {
      notify('环境检查失败: ' + errText(e))
    }
  }

  async function loadSettings() {
    try {
      settings = await api.GetSettings()
    } catch {}
  }

  async function loadJobs() {
    try {
      jobs = (await api.GetJobs()) ?? []
    } catch {}
  }

  async function loadRules() {
    try {
      rules = await api.RulesStatus()
    } catch {}
  }

  function upsert(j: any) {
    const i = jobs.findIndex((x) => x.id === j.id)
    if (i >= 0) jobs[i] = j
    else jobs.push(j)
  }

  async function addFiles() {
    try {
      const paths = await api.PickFiles()
      if (paths?.length) {
        await api.AddFiles(paths)
        await loadJobs()
      }
    } catch (e) {
      notify('添加失败: ' + errText(e))
    }
  }

  async function addFolder() {
    try {
      const paths = await api.PickFolder()
      if (paths?.length) {
        await api.AddFiles(paths)
        await loadJobs()
      }
    } catch (e) {
      notify('添加失败: ' + errText(e))
    }
  }

  async function dropFiles(paths: string[]) {
    if (!paths?.length) return
    try {
      const added = await api.AddPaths(paths)
      await loadJobs()
      notify(added?.length ? `已添加 ${added.length} 个视频` : '未发现可添加的视频文件')
    } catch (e) {
      notify('拖拽添加失败: ' + errText(e))
    }
  }

  async function copyKeyframes() {
    const kfs = selFrames?.keyframes
    if (!kfs?.length) return
    try {
      await navigator.clipboard.writeText(kfs.join(', '))
      notify(`已复制 ${kfs.length} 个关键帧时间点`)
    } catch {
      notify('复制失败：剪贴板不可用')
    }
  }

  function normalize() {
    settings.bitrateKbps = Number(settings.bitrateKbps) || 0
    settings.crf = Number(settings.crf) || 0
    settings.maxHeight = Number(settings.maxHeight) || 0
    settings.concurrency = Number(settings.concurrency) || 1
    settings.audioMode = settings.audioMode || 'auto'
    settings.audioBitrateKbps = Number(settings.audioBitrateKbps) || 160
    settings.sampleRate = Number(settings.sampleRate) || 0
  }

  function openTranscode(job: any | null) {
    normalize()
    tcJob = job
    tcErr = ''
    tcOpen = true
  }

  async function submitTranscode() {
    normalize()
    tcBusy = true
    tcErr = ''
    try {
      if (tcJob) {
        await api.TranscodeJob(tcJob.id, settings)
        notify('已开始转码')
      } else {
        settings = await api.SaveSettings(settings)
        await api.Start(settings)
        notify('已开始批量转码')
      }
      tcOpen = false
      await loadJobs()
    } catch (e) {
      tcErr = errText(e)
    } finally {
      tcBusy = false
    }
  }

  async function cancelAll() {
    try {
      await api.CancelAll()
    } catch {}
  }

  async function cancelJob(id: string) {
    try {
      await api.CancelJob(id)
    } catch {}
  }

  async function removeJob(id: string) {
    try {
      await api.RemoveJob(id)
      jobs = jobs.filter((j) => j.id !== id)
      if (selectedId === id) selectedId = null
    } catch {}
  }

  async function pickOutput() {
    try {
      const dir = await api.PickOutputDir()
      if (dir) settings.outputDir = dir
    } catch {}
  }

  async function detect(job: any) {
    selectedId = job.id
    const p = job.inputPath
    if (!p || frameBusy[p]) return
    frameBusy[p] = true
    delete frameErr[p]
    try {
      const res = await api.DetectFrames(p)
      frames[p] = res?.frame
      if (res?.info) infos[p] = res.info
    } catch (e) {
      frameErr[p] = errText(e)
      notify('检测帧失败: ' + frameErr[p])
    } finally {
      frameBusy[p] = false
    }
  }

  async function scanKeyframes(job: any) {
    const p = job.inputPath
    if (!p || scanBusy[p]) return
    scanBusy[p] = true
    delete frameErr[p]
    try {
      frames[p] = await api.ScanKeyframes(p)
      kfScanned[p] = true
    } catch (e) {
      frameErr[p] = errText(e)
      notify('扫描关键帧失败: ' + frameErr[p])
    } finally {
      scanBusy[p] = false
    }
  }

  function openAAC(job: any) {
    normalize()
    aacJob = job
    aacErr = ''
    aacOpen = true
  }

  async function submitAAC() {
    if (!aacJob) return
    normalize()
    aacBusy = true
    aacErr = ''
    try {
      await api.ConvertAudio(aacJob.inputPath, settings)
      notify('已开始音频转 AAC（视频流直接复制）')
      aacOpen = false
      await loadJobs()
    } catch (e) {
      aacErr = errText(e)
    } finally {
      aacBusy = false
    }
  }

  async function analyzeAudio(job: any) {
    const p = job.inputPath
    if (!p || audioBusy[p]) return
    audioBusy[p] = true
    delete audioErr[p]
    try {
      audioStats[p] = await api.AnalyzeAudio(p)
    } catch (e) {
      audioErr[p] = errText(e)
      notify('音量分析失败: ' + audioErr[p])
    } finally {
      audioBusy[p] = false
    }
  }

  async function validateOne(job: any) {
    selectedId = job.id
    const p = job.inputPath
    if (!p || validating[p]) return
    validating[p] = true
    try {
      const res = await api.Validate([p])
      applyValidate(res)
    } catch (e) {
      notify('校验失败: ' + errText(e))
    } finally {
      validating[p] = false
    }
  }

  function applyValidate(res: any[]) {
    for (const v of res ?? []) {
      reports[v.path] = v.report ?? { error: v.error }
    }
  }

  async function loadMock() {
    try {
      await api.LoadMockRules()
      await loadRules()
      notify('已载入示例规则')
    } catch (e) {
      notify('载入失败: ' + errText(e))
    }
  }

  async function checkUpdate() {
    updateBusy = true
    try {
      const res = await api.CheckUpdate()
      updateState = res
      if (!res.hasUpdate) notify('已是最新版本 v' + res.current)
    } catch (e) {
      notify('检查更新失败: ' + errText(e))
    } finally {
      updateBusy = false
    }
  }

  async function downloadUpdate() {
    updateBusy = true
    updateDownloaded = false
    updateProgress = { done: 0, total: updateState?.size || 0 }
    try {
      await api.DownloadUpdate()
      updateDownloaded = true
      notify('更新已下载，请选择安装方式')
    } catch (e) {
      notify('下载更新失败: ' + errText(e))
    } finally {
      updateBusy = false
    }
  }

  async function applyUpdate(relaunch: boolean) {
    try {
      updateBusy = true
      await api.ApplyUpdate(relaunch)
      notify(relaunch ? '正在重启…' : '已安装，下次启动生效')
    } catch (e) {
      notify('安装失败: ' + errText(e))
      updateBusy = false
    }
  }

  function fmtSize(n: number): string {
    if (!n) return ''
    const units = ['B', 'KB', 'MB', 'GB']
    let v = n
    let i = 0
    while (v >= 1024 && i < units.length - 1) {
      v /= 1024
      i++
    }
    return (i === 0 || v >= 10 ? v.toFixed(0) : v.toFixed(1)) + units[i]
  }

  function openDetail(job: any) {
    selectedId = job.id
    if (!frames[job.inputPath] && !frameBusy[job.inputPath]) detect(job)
  }

  function baseName(p: string): string {
    if (!p) return ''
    const parts = p.split(/[\\/]/)
    return parts[parts.length - 1]
  }

  function sourceLabel(job: any): string {
    const v = job.info?.video
    if (!v) return '—'
    return `${v.codec.toUpperCase()} ${v.width}x${v.height}`
  }

  function statusText(s: string): string {
    return (
      {
        queued: '排队',
        running: '转码中',
        done: '完成',
        failed: '失败',
        canceled: '已取消',
      }[s] ?? s
    )
  }

  function statusClass(s: string): string {
    return (
      {
        queued: 'dim',
        running: 'blue',
        done: 'green',
        failed: 'red',
        canceled: 'amber',
      }[s] ?? 'dim'
    )
  }

  function ruleClass(s: string): string {
    return { pass: 'green', fail: 'red', warn: 'amber', info: 'blue', skip: 'dim' }[s] ?? 'dim'
  }

  function ruleStatusText(s: string): string {
    return ({ pass: '通过', fail: '未通过', warn: '警告', info: '说明', skip: '跳过' } as Record<string, string>)[s] ?? s
  }

  const SPEC_LABELS: Record<string, string> = {
    spec_duration: '时长',
    spec_resolution: '分辨率',
    spec_bitrate: '码率',
    spec_fps: '帧率',
    spec_audio_sample_rate: '采样率',
  }

  const RULE_LABELS: Record<string, string> = {
    duration_range: '时长',
    resolution_min: '分辨率',
    resolution_max: '分辨率',
    codec_in: '编码',
    audio_track_count: '音轨',
    audio_channels_max: '声道',
    fps_range: '帧率',
    not_vfr: '帧率类型',
  }

  function specLabel(id: string): string {
    return SPEC_LABELS[id] ?? id
  }

  function ruleLabel(r: any): string {
    return RULE_LABELS[r.type] ?? r.ruleId ?? r.type
  }

  function fmtDuration(sec: number): string {
    if (!sec) return '—'
    const t = Math.round(sec)
    const h = Math.floor(t / 3600)
    const m = Math.floor((t % 3600) / 60)
    const s = t % 60
    return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}` : `${m}:${String(s).padStart(2, '0')}`
  }

  function fmtKhz(hz?: number): string {
    if (!hz) return '—'
    return (hz % 1000 === 0 ? String(hz / 1000) : (hz / 1000).toFixed(1)) + ' kHz'
  }

  function fmtKbps(bps?: number): string {
    return bps ? Math.round(bps / 1000) + ' kb/s' : '—'
  }

  const MIN_CLIP_SEC = 5 * 60

  function parseTC(s: string): number | null {
    if (!s || !s.trim()) return null
    const parts = s.trim().split(':')
    if (parts.length > 3) return null
    const nums = parts.map((p) => Number(p))
    if (nums.some((n) => !Number.isFinite(n) || n < 0)) return null
    if (nums.length === 1) return nums[0]
    if (nums.length === 2) return nums[0] * 60 + nums[1]
    return nums[0] * 3600 + nums[1] * 60 + nums[2]
  }

  function clipWindow(): number | null {
    const a = parseTC(clipStart)
    const b = parseTC(clipEnd)
    if (a == null || b == null) return null
    return b - a
  }

  function hms(sec: number): string {
    const t = Math.max(0, Math.round(sec))
    const h = Math.floor(t / 3600)
    const m = Math.floor((t % 3600) / 60)
    const s = t % 60
    return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`
  }

  async function openClip(job: any) {
    clipJob = job
    clipStart = '00:00:00'
    clipEnd = ''
    clipSourceDuration = job.info?.duration || 0
    clipErr = ''
    clipBusy = false
    if (clipSourceDuration) {
      clipEnd = hms(clipSourceDuration)
      return
    }
    try {
      const info = await api.Probe(job.inputPath)
      clipSourceDuration = info?.duration || 0
      if (clipSourceDuration) clipEnd = hms(clipSourceDuration)
    } catch {}
  }

  async function submitClip() {
    if (!clipJob) return
    clipErr = ''
    const win = clipWindow()
    if (win == null) {
      clipErr = '请输入有效时间：hh:mm:ss、mm:ss 或秒数'
      return
    }
    if (win <= MIN_CLIP_SEC) {
      clipErr = '剪辑时长必须大于 5 分钟'
      return
    }
    clipBusy = true
    try {
      await api.Clip(clipJob.inputPath, clipStart, clipEnd)
      notify('已开始剪辑')
      clipJob = null
      await loadJobs()
    } catch (e) {
      clipErr = errText(e)
    } finally {
      clipBusy = false
    }
  }
</script>

<div class="app">
  <header>
    <div class="brand">
      <span class="logo">▶</span>
      <div>
        <h1>{env.title || '师说转码校验工具'}</h1>
        <p class="sub">师说附属 · 详情校验 / 转码 / 转 AAC / 剪辑</p>
      </div>
    </div>
  </header>

  {#if !env.ok}
    <div class="banner bad">
      未找到 ffmpeg/ffprobe：请将二进制放到程序旁的 bin/ 目录、用 embedff 构建，或安装到 PATH。
      {#if env.error}<br /><span class="dim">{env.error}</span>{/if}
    </div>
  {/if}

  {#if updateState?.hasUpdate}
    <div class="banner update">
      <div class="upd-text">
        发现新版本 <b>v{updateState.latest}</b>(当前 v{updateState.current}){#if updateState.notes}<span class="dim"> · {updateState.notes}</span>{/if}
      </div>
      <div class="upd-actions">
        {#if !updateDownloaded}
          <button class="btn primary" onclick={downloadUpdate} disabled={updateBusy}>
            {updateBusy ? `下载中 ${updatePct}%` : `下载更新${updateState.size ? ' (' + fmtSize(updateState.size) + ')' : ''}`}
          </button>
        {:else}
          <button class="btn primary" onclick={() => applyUpdate(true)} disabled={updateBusy}>立即重启安装</button>
          <button class="btn" onclick={() => applyUpdate(false)} disabled={updateBusy}>退出时安装</button>
        {/if}
      </div>
    </div>
  {/if}

  <div class="toolbar">
    <div class="left">
      <button class="btn primary" onclick={addFiles} disabled={!env.ok}>+ 添加文件</button>
      <button class="btn" onclick={addFolder} disabled={!env.ok}>+ 添加文件夹</button>
      {#if jobs.length > 0}
        <span class="summary">共 {jobs.length} · 完成 {doneCount} · 失败 {failCount}</span>
      {/if}
      <span class="summary drop-hint">可拖拽视频或文件夹到窗口</span>
    </div>
    <div class="right">
      <button class="btn" onclick={cancelAll} disabled={!busy}>取消全部</button>
      <button class="btn primary" onclick={() => openTranscode(null)} disabled={!env.ok || jobs.length === 0}>批量转码</button>
    </div>
  </div>

  <main>
    <section class="queue">
      {#if jobs.length === 0}
        <div class="empty">添加或拖拽视频/文件夹后，行内可「详情 / 转码 / 转 AAC / 剪辑」；详情里可执行规格校验。</div>
      {:else}
        <div class="table-head">
          <span class="c-name">文件</span>
          <span class="c-info">源</span>
          <span class="c-status">状态</span>
          <span class="c-progress">进度</span>
          <span class="c-actions">操作</span>
        </div>
        {#each jobs as job (job.id)}
          <div class="row" class:selected={job.id === selectedId} onclick={() => openDetail(job)}>
            <div class="c-name" title={job.inputPath}>{baseName(job.inputPath)}{#if job.kind === 'clip'}<span class="kind">剪辑</span>{:else if job.kind === 'aac'}<span class="kind">AAC</span>{/if}</div>
            <div class="c-info">{sourceLabel(job)}</div>
            <div class="c-status"><span class="tag {statusClass(job.status)}">{statusText(job.status)}</span></div>
            <div class="c-progress">
              <div class="bar"><span style="width:{job.progress || 0}%"></span></div>
              <span class="pct">{(job.progress || 0).toFixed(0)}% {job.speed || ''} {job.eta ? '· 剩 ' + job.eta : ''}</span>
            </div>
            <div class="c-actions" onclick={(e) => e.stopPropagation()}>
              <button class="mini" onclick={() => openDetail(job)}>详情</button>
              <button class="mini" onclick={() => openTranscode(job)} disabled={!env.ok}>转码</button>
              <button class="mini" onclick={() => openAAC(job)} disabled={!env.ok}>转 AAC</button>
              <button class="mini" onclick={() => openClip(job)} disabled={!env.ok}>剪辑</button>
              {#if job.status === 'running'}
                <button class="mini danger" onclick={() => cancelJob(job.id)}>取消</button>
              {:else}
                <button class="mini" onclick={() => removeJob(job.id)}>移除</button>
              {/if}
            </div>
          </div>
        {/each}
      {/if}
    </section>

  </main>

  <footer class="statusbar">
    <div class="env">
      {#if env.ok}
        <span class="pill ok">ffmpeg {env.source}</span>
        {#if env.version}<span class="pill" title={env.version}>{env.version.split(' ')[2] ?? 'ok'}</span>{/if}
        {#if env.hwEncoders?.length}<span class="pill">硬件: {env.hwEncoders.join(', ')}</span>{/if}
      {:else}
        <span class="pill bad">ffmpeg 未就绪</span>
      {/if}
      <span class="pill" class:ok={rules.available}>
        规则 {rules.available ? `v${rules.version}(${rules.source})` : '本地规格校验'}
      </span>
      {#if !rules.available}
        <button class="link" onclick={loadMock}>载入示例规则</button>
      {/if}
      <span class="pill">v{appVersion}</span>
    </div>
    <button class="link" onclick={checkUpdate} disabled={updateBusy}>检查更新</button>
  </footer>

  {#if selected}
    <div class="modal-back" onclick={() => (selectedId = null)}>
      <div class="modal" onclick={(e) => e.stopPropagation()}>
        <div class="modal-head">
          <h2 title={selected.inputPath}>{baseName(selected.inputPath)}</h2>
          <button class="btn" onclick={() => (selectedId = null)}>关闭</button>
        </div>
        <div class="modal-body">
          <section>
            <h3>媒体信息</h3>
            {#if selInfo}
              <div class="kv">
                <span>文件</span><b>{fmtSize(selInfo.size) || '—'}{selInfo.format ? ' · ' + selInfo.format.toUpperCase() : ''}{selInfo.bitRate ? ' · 总码率 ' + fmtKbps(selInfo.bitRate) : ''}</b>
                <span>时长</span><b>{fmtDuration(selInfo.duration)}</b>
                {#if selInfo.video}
                  <span>视频</span><b>{selInfo.video.codec.toUpperCase()}{selInfo.video.profile ? ' ' + selInfo.video.profile : ''} · {selInfo.video.width}x{selInfo.video.height} · {selInfo.video.bitDepth}bit · {selInfo.video.pixFmt}{selInfo.video.isHdr ? ' · HDR' : ''}{selInfo.video.isDolbyVision ? ' · DV' : ''}</b>
                  <span>帧率</span><b>{selInfo.video.fps ? selInfo.video.fps.toFixed(2) + ' fps' : '—'} · {selInfo.video.isVfr ? '可变（VFR）' : '恒定（CFR）'}{selInfo.video.rotation ? ' · 旋转 ' + selInfo.video.rotation + '°' : ''}</b>
                  {#if selInfo.video.colorPrimaries || selInfo.video.colorTransfer}
                    <span>色彩</span><b>{selInfo.video.colorPrimaries || '—'} / {selInfo.video.colorTransfer || '—'}</b>
                  {/if}
                {/if}
                <span>原始音轨</span><b>{selInfo.audios?.length ?? 0} 条</b>
                {#each selInfo.audios ?? [] as a}
                  <span class="dim">↳ 源音轨</span><b>#{a.index} {a.codec.toUpperCase()}{a.profile ? ' (' + a.profile + ')' : ''} · {a.channels}ch {a.channelLayout} · {fmtKhz(a.sampleRate)} · {fmtKbps(a.bitRate)}{a.default ? ' · 默认' : ''}{a.language ? ' · ' + a.language : ''}{a.title ? ' · ' + a.title : ''}</b>
                {/each}
              </div>
              <p class="hint">转码将只保留一条最正常的音轨，其余全部丢弃；AAC 立体声可直通，其他编码会重编码为 AAC-LC 160k。</p>
              {#if selInfo.audios?.length}
                <div class="kf-head">
                  <span class="dim">音量（第一条音轨）</span>
                  {#if selected}
                    <button class="mini" onclick={() => analyzeAudio(selected)} disabled={audioBusy[selPath]}>
                      {audioBusy[selPath] ? '分析中…' : selAudio ? '重新分析' : '分析音量'}
                    </button>
                  {/if}
                </div>
                {#if audioBusy[selPath]}
                  <p class="dim">正在解码音轨，长视频可能需要一会儿…</p>
                {:else if selAudio}
                  <div class="kv">
                    <span>平均音量</span><b>{selAudio.meanDb.toFixed(1)} dB</b>
                    <span>最大音量</span><b>{selAudio.maxDb.toFixed(1)} dB</b>
                  </div>
                  <p class="hint">课堂录音建议平均音量 -24 ~ -12 dB；最大音量接近 0 dB 说明可能爆音。</p>
                {:else if audioErr[selPath]}
                  <p class="bad-text">音量分析失败：{audioErr[selPath]}</p>
                {/if}
              {/if}
            {:else if frameBusy[selPath]}
              <p class="dim">正在探测媒体信息…</p>
            {:else if frameErr[selPath]}
              <p class="dim">暂未获取到媒体信息。</p>
            {:else}
              <p class="dim">打开详情会自动读取。</p>
            {/if}
          </section>

          <section>
            <div class="sec-head">
              <h3>帧检测</h3>
              {#if selected}
                <button class="mini" onclick={() => scanKeyframes(selected)} disabled={!selInfo || scanBusy[selPath] || frameBusy[selPath]}>
                  {scanBusy[selPath] ? '扫描中…' : kfScanned[selPath] ? '重新扫描' : '扫描关键帧'}
                </button>
              {/if}
            </div>
            {#if scanBusy[selPath]}
              {@const fp = frameProgress[selPath]}
              <div class="fp">
                <div class="bar"><span style="width:{fp?.pct ?? 0}%"></span></div>
                <span class="pct">{fp?.stage || '扫描关键帧'} · {Math.round(fp?.pct ?? 0)}%</span>
              </div>
            {:else if selFrames}
              <div class="kv">
                <span>时长</span><b>{fmtDuration(selFrames.duration || selInfo?.duration || 0)}</b>
                <span>帧数</span><b>{selFrames.nbFrames}{selFrames.estimated ? '（估算）' : ''}</b>
                <span>名义帧率</span><b>{selFrames.rFrameRate || '—'} · 平均 {selFrames.avgFrameRate || '—'}</b>
                <span>计算帧率</span><b>{selFrames.computedFps ? selFrames.computedFps.toFixed(2) + ' fps' : '—'}</b>
                <span>帧率类型</span><b>{selFrames.isVfr ? '可变帧率（VFR）' : '恒定帧率（CFR）'}</b>
                {#if kfScanned[selPath]}
                  <span>关键帧</span><b>{selFrames.keyframeCount} 个{#if selFrames.avgKeyframeInterval} · 平均间隔 {selFrames.avgKeyframeInterval.toFixed(2)}s · 最大 {selFrames.maxKeyframeInterval.toFixed(2)}s{/if}</b>
                {/if}
              </div>
              {#if frameErr[selPath]}
                <p class="bad-text">关键帧扫描失败：{frameErr[selPath]}</p>
              {/if}
              {#if kfScanned[selPath] && selFrames.keyframes?.length}
                <div class="kf-head">
                  <span class="dim">关键帧时间点（秒）</span>
                  <button class="mini" onclick={copyKeyframes}>复制全部</button>
                </div>
                <div class="kf-list">
                  {#each selFrames.keyframes.slice(0, 200) as t}
                    <span class="kf">{t.toFixed(2)}s</span>
                  {/each}
                  {#if selFrames.keyframes.length > 200}
                    <span class="kf dim">… 共 {selFrames.keyframes.length} 个</span>
                  {/if}
                </div>
              {:else if !kfScanned[selPath]}
                <p class="dim">仅展示元数据；点「扫描关键帧」后再列时间线。</p>
              {/if}
            {:else if frameBusy[selPath]}
              <p class="dim">读取元数据…</p>
            {:else if frameErr[selPath]}
              <p class="bad-text">读取失败：{frameErr[selPath]}</p>
            {:else}
              <p class="dim">打开详情会自动读取元数据。</p>
            {/if}
          </section>

          <section>
            <div class="sec-head">
              <h3>校验</h3>
              {#if selected}
                <button class="mini" onclick={() => validateOne(selected)} disabled={!env.ok || validating[selPath]}>
                  {validating[selPath] ? '校验中…' : selReport ? '重新校验' : '执行校验'}
                </button>
              {/if}
            </div>
            {#if validating[selPath]}
              <div class="fp">
                <div class="bar indeterminate"><span></span></div>
                <span class="pct">正在校验：本地规格{#if rules.available} + 远程规则{/if}…</span>
              </div>
            {/if}
            {#if selReport?.error}
              <p class="bad-text">{selReport.error}</p>
            {:else if selReport}
              {@const spec = (selReport.results ?? []).filter((r: any) => r.type === 'spec')}
              {@const remote = (selReport.results ?? []).filter((r: any) => r.type !== 'spec')}
              {@const issues = remote.filter((r: any) => r.status !== 'pass')}
              <div class="verdict" class:pass={selReport.passed} class:fail={!selReport.passed}>
                {selReport.passed ? '通过' : '未通过'} · 错误 {selReport.errorCount} · 警告 {selReport.warnCount} · {selReport.version ? `远程规则 v${selReport.version}` : '本地规格校验'}
              </div>
              {#if selReport.note}<p class="hint">{selReport.note}</p>{/if}
              {#if spec.length}
                <div class="spec-grid">
                  {#each spec as r}
                    <div class="spec-item" class:bad={r.status === 'fail'}>
                      <span class="spec-name">{specLabel(r.ruleId)}</span>
                      <span class="spec-val">{r.message}</span>
                      <span class="spec-state" class:bad={r.status === 'fail'}>{r.status === 'fail' ? '✗' : '✓'}</span>
                    </div>
                  {/each}
                </div>
              {/if}
              {#if issues.length}
                <ul class="rules">
                  {#each issues as r}
                    <li>
                      <span class="tag {ruleClass(r.status)}">{ruleStatusText(r.status)}</span>
                      <span class="rlabel">{ruleLabel(r)}</span>
                      <span class="rmsg">{r.message}</span>
                    </li>
                  {/each}
                </ul>
              {:else if remote.length}
                <p class="hint">远程规则 {remote.length} 项全部通过</p>
              {/if}
            {:else}
              <p class="dim">点击「执行校验」运行本地规格校验；有远程规则时一并执行。</p>
            {/if}
          </section>

          {#if selected.outputPath}
            <section>
              <h3>输出</h3>
              <p class="dim break">{selected.outputPath}</p>
              <button class="btn" onclick={() => api.RevealInExplorer(selected.outputPath)}>在文件夹中显示</button>
            </section>
          {/if}

          {#if selected.err}
            <section>
              <h3>错误</h3>
              <pre>{selected.err}</pre>
            </section>
          {/if}
        </div>
      </div>
    </div>
  {/if}

  {#if clipJob}
    <div class="modal-back" onclick={() => (clipJob = null)}>
      <div class="modal clip-modal" onclick={(e) => e.stopPropagation()}>
        <div class="modal-head">
          <h2 title={clipJob.inputPath}>剪辑 · {baseName(clipJob.inputPath)}</h2>
          <button class="btn" onclick={() => (clipJob = null)}>关闭</button>
        </div>
        <div class="modal-body">
          <p class="hint">
            按开始/结束时间重编码剪辑（H.264 单音轨），时长必须大于 5 分钟。支持 hh:mm:ss、mm:ss 或秒数。
          </p>
          <div class="clip-form">
            <label class="field">
              <span>开始时间</span>
              <input type="text" bind:value={clipStart} placeholder="00:10:00" />
            </label>
            <label class="field">
              <span>结束时间</span>
              <input type="text" bind:value={clipEnd} placeholder="00:45:00" />
            </label>
          </div>
          <p class="dim">
            {#if clipSourceDuration}源时长 {hms(clipSourceDuration)} · {/if}
            {#if clipWindowSec != null}
              <span class:bad-text={clipWindowSec <= MIN_CLIP_SEC}>剪辑时长 {Math.floor(clipWindowSec / 60)} 分 {Math.round(clipWindowSec % 60)} 秒</span>
            {:else}
              等待输入
            {/if}
          </p>
          {#if clipErr}<p class="bad-text">{clipErr}</p>{/if}
          <div class="clip-actions">
            <button class="btn primary" onclick={submitClip} disabled={clipBusy}>{clipBusy ? '提交中…' : '开始剪辑'}</button>
            <button class="btn" onclick={() => (clipJob = null)}>取消</button>
          </div>
        </div>
      </div>
    </div>
  {/if}

  {#if tcOpen}
    <div class="modal-back" onclick={() => (tcOpen = false)}>
      <div class="modal tc-modal" onclick={(e) => e.stopPropagation()}>
        <div class="modal-head">
          <h2 title={tcJob?.inputPath}>{tcJob ? '转码 · ' + baseName(tcJob.inputPath) : '批量转码'}</h2>
          <button class="btn" onclick={() => (tcOpen = false)}>关闭</button>
        </div>
        <div class="modal-body">
          <p class="hint">
            {tcJob ? '处理当前文件，参数作为下次默认值保存。' : '按并发数处理队列中所有「排队」文件，参数作为下次默认值保存。'}
          </p>
          <div class="form-group">
            <span class="form-cap">视频</span>
            <div class="form-grid">
              <label class="field">
                <span>目标码率 (kbps)</span>
                <input type="number" min="0" step="100" bind:value={settings.bitrateKbps} />
              </label>
              <label class="field">
                <span>CRF 质量 (0 = 用码率)</span>
                <input type="number" min="0" max="51" step="1" bind:value={settings.crf} />
              </label>
              <label class="field">
                <span>编码速度 (preset)</span>
                <select bind:value={settings.preset}>
                  <option value="ultrafast">ultrafast — 最快，体积最大</option>
                  <option value="veryfast">veryfast — 很快，体积较大</option>
                  <option value="fast">fast — 较快</option>
                  <option value="medium">medium — 均衡（默认）</option>
                  <option value="slow">slow — 较慢，体积更小</option>
                  <option value="slower">slower — 很慢，体积最小</option>
                </select>
              </label>
              <label class="field">
                <span>最大高度 (0 = 原始)</span>
                <input type="number" min="0" step="2" bind:value={settings.maxHeight} />
              </label>
              <label class="field">
                <span>HDR 处理</span>
                <select bind:value={settings.hdrMode}>
                  <option value="tonemap">转 SDR (tonemap，兼容最好)</option>
                  <option value="keep">保留 10-bit HDR</option>
                </select>
              </label>
              <label class="field">
                <span>编码器</span>
                <select bind:value={settings.encoder}>
                  <option value="">自动 (libx264)</option>
                  {#each env.hwEncoders ?? [] as hw}
                    <option value={hw}>{hw} (硬件)</option>
                  {/each}
                </select>
              </label>
            </div>
          </div>
          <div class="form-group">
            <span class="form-cap">音频</span>
            <div class="form-grid">
              <label class="field">
                <span>音频编码</span>
                <select bind:value={settings.audioMode}>
                  <option value="auto">自动 — 可直通时复制</option>
                  <option value="aac">重编码为 AAC</option>
                </select>
              </label>
              {#if settings.audioMode === 'aac'}
                <label class="field">
                  <span>音频码率</span>
                  <select bind:value={settings.audioBitrateKbps}>
                    <option value={128}>128 kb/s</option>
                    <option value={160}>160 kb/s</option>
                    <option value={192}>192 kb/s</option>
                  </select>
                </label>
              {/if}
              <label class="field">
                <span>音频采样率</span>
                <select bind:value={settings.sampleRate}>
                  <option value={0}>保持原样</option>
                  <option value={16000}>16 kHz — 语音 / ASR</option>
                  <option value={44100}>44.1 kHz</option>
                  <option value={48000}>48 kHz</option>
                </select>
              </label>
            </div>
          </div>
          <div class="form-group">
            <span class="form-cap">输出</span>
            <div class="form-grid">
              <label class="field">
                <span>输出目录</span>
                <div class="row-inline">
                  <input type="text" readonly value={settings.outputDir} placeholder="默认与源文件同目录" />
                  <button class="btn" onclick={pickOutput}>选择</button>
                </div>
              </label>
              <label class="field">
                <span>命名模板</span>
                <input type="text" bind:value={settings.nameTemplate} placeholder="{name}_h264.mp4" />
              </label>
              {#if !tcJob}
                <div class="field">
                  <span>并发转码数</span>
                  <div class="seg">
                    {#each [1, 2, 3, 4] as n}
                      <button type="button" class="seg-btn" class:active={settings.concurrency === n} onclick={() => (settings.concurrency = n)}>{n}</button>
                    {/each}
                  </div>
                  <span class="hint">同时转码的文件数；软件编码建议 2，硬件编码或 4K 素材建议 1–2。</span>
                </div>
              {/if}
            </div>
          </div>
          {#if tcErr}<p class="bad-text">{tcErr}</p>{/if}
          <div class="clip-actions">
            <button class="btn primary" onclick={submitTranscode} disabled={tcBusy}>
              {tcBusy ? '提交中…' : tcJob ? '开始转码' : '开始批量转码'}
            </button>
            <button class="btn" onclick={() => (tcOpen = false)}>取消</button>
          </div>
        </div>
      </div>
    </div>
  {/if}

  {#if aacOpen}
    <div class="modal-back" onclick={() => (aacOpen = false)}>
      <div class="modal aac-modal" onclick={(e) => e.stopPropagation()}>
        <div class="modal-head">
          <h2 title={aacJob?.inputPath}>转 AAC · {baseName(aacJob?.inputPath || '')}</h2>
          <button class="btn" onclick={() => (aacOpen = false)}>关闭</button>
        </div>
        <div class="modal-body">
          <p class="hint">只重编码第一条音轨为 AAC，视频流直接复制；可重采样，输出为独立文件 {baseName(aacJob?.inputPath || '') ? baseName(aacJob.inputPath).replace(/\.[^.]+$/, '') + '_aac.mp4' : ''}。</p>
          <div class="form-group">
            <span class="form-cap">音频</span>
            <div class="clip-form">
              <label class="field">
                <span>音频码率</span>
                <select bind:value={settings.audioBitrateKbps}>
                  <option value={128}>128 kb/s</option>
                  <option value={160}>160 kb/s</option>
                  <option value={192}>192 kb/s</option>
                </select>
              </label>
              <label class="field">
                <span>采样率</span>
                <select bind:value={settings.sampleRate}>
                  <option value={0}>保持原样</option>
                  <option value={16000}>16 kHz — 语音 / ASR</option>
                  <option value={44100}>44.1 kHz</option>
                  <option value={48000}>48 kHz</option>
                </select>
              </label>
            </div>
          </div>
          <p class="dim">16 kHz 为降采样，仅适合人声；升采样不会增加音质信息。</p>
          {#if aacErr}<p class="bad-text">{aacErr}</p>{/if}
          <div class="clip-actions">
            <button class="btn primary" onclick={submitAAC} disabled={aacBusy}>{aacBusy ? '提交中…' : '开始转换'}</button>
            <button class="btn" onclick={() => (aacOpen = false)}>取消</button>
          </div>
        </div>
      </div>
    </div>
  {/if}

  {#if toast}<div class="toast">{toast}</div>{/if}
</div>

<style>
  .app {
    display: flex;
    flex-direction: column;
    height: 100vh;
    background: var(--bg);
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 12px 18px;
    border-bottom: 1px solid var(--border);
    background: var(--bg-panel);
  }
  .statusbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
    padding: 7px 18px;
    border-top: 1px solid var(--border);
    background: var(--bg-panel);
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .logo {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 9px;
    background: linear-gradient(135deg, var(--accent), #7c3aed);
    color: #fff;
    font-size: 16px;
  }
  h1 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
  }
  .sub {
    margin: 2px 0 0;
    font-size: 12px;
    color: var(--text-dim);
  }
  .env {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .pill {
    padding: 4px 9px;
    border-radius: 999px;
    font-size: 12px;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    color: var(--text-dim);
    white-space: nowrap;
  }
  .pill.ok {
    color: var(--green);
    border-color: rgba(34, 197, 94, 0.35);
  }
  .pill.bad {
    color: var(--red);
    border-color: rgba(239, 68, 68, 0.35);
  }
  .link {
    background: none;
    border: none;
    color: var(--accent);
    font-size: 12px;
    text-decoration: underline;
    padding: 0;
  }

  .banner {
    padding: 10px 18px;
    font-size: 13px;
    background: rgba(239, 68, 68, 0.12);
    border-bottom: 1px solid rgba(239, 68, 68, 0.3);
    color: #fecaca;
  }
  .banner.update {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    background: rgba(59, 130, 246, 0.12);
    border-bottom-color: rgba(59, 130, 246, 0.35);
    color: #bfdbfe;
  }
  .upd-text {
    line-height: 1.5;
  }
  .upd-actions {
    display: flex;
    gap: 8px;
    flex-shrink: 0;
  }

  .toolbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 18px;
    gap: 12px;
  }
  .toolbar .left,
  .toolbar .right {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .summary {
    color: var(--text-dim);
    font-size: 12px;
    margin-left: 6px;
  }
  .drop-hint {
    margin-left: auto;
  }

  .btn {
    padding: 7px 13px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--bg-elev);
    color: var(--text);
    font-size: 13px;
    transition: 0.15s;
  }
  .btn:hover:not(:disabled) {
    background: var(--bg-hover);
    border-color: #3a4a5c;
  }
  .btn:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
  .btn.primary {
    background: var(--accent-2);
    border-color: var(--accent-2);
    color: #fff;
  }
  .btn.primary:hover:not(:disabled) {
    background: var(--accent);
  }

  main {
    flex: 1;
    display: flex;
    flex-direction: column;
    padding: 0 18px 18px;
    min-height: 0;
  }

  .queue {
    background: var(--bg-panel);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    overflow: auto;
    min-height: 0;  }
  .empty {
    display: grid;
    place-items: center;
    height: 100%;
    color: var(--text-dim);
    padding: 40px;
    text-align: center;
    line-height: 1.7;
  }

  .table-head,
  .row {
    display: grid;
    grid-template-columns: minmax(160px, 2fr) 1.3fr 90px 1.6fr auto;
    align-items: center;
    gap: 10px;
    padding: 10px 14px;
  }
  .table-head {
    position: sticky;
    top: 0;
    z-index: 1;
    background: var(--bg-elev);
    color: var(--text-dim);
    font-size: 12px;
    border-bottom: 1px solid var(--border);
  }
  .row {
    border-bottom: 1px solid rgba(42, 53, 67, 0.6);
    cursor: pointer;
    font-size: 13px;
  }
  .row:hover {
    background: var(--bg-hover);
  }
  .row.selected {
    background: rgba(59, 130, 246, 0.12);
    box-shadow: inset 3px 0 0 var(--accent);
  }
  .c-name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .c-info {
    color: var(--text-dim);
    font-size: 12px;
  }
  .c-progress {
    display: flex;
    flex-direction: column;
    gap: 3px;
  }
  .bar {
    height: 6px;
    border-radius: 4px;
    background: var(--bg-elev);
    overflow: hidden;
  }
  .bar span {
    display: block;
    height: 100%;
    background: linear-gradient(90deg, var(--accent), #22c55e);
    transition: width 0.3s;
  }
  .bar.indeterminate span {
    width: 35%;
    animation: bar-slide 1.1s ease-in-out infinite;
  }
  @keyframes bar-slide {
    0% {
      transform: translateX(-100%);
    }
    100% {
      transform: translateX(320%);
    }
  }
  .pct {
    font-size: 11px;
    color: var(--text-dim);
  }
  .fp {
    display: flex;
    flex-direction: column;
    gap: 6px;
    max-width: 360px;
  }
  .c-actions {
    display: flex;
    gap: 5px;
    justify-content: flex-end;
  }
  .mini {
    padding: 4px 8px;
    font-size: 12px;
    border-radius: 6px;
    border: 1px solid var(--border);
    background: var(--bg-elev);
    color: var(--text-dim);
  }
  .mini:hover:not(:disabled) {
    color: var(--text);
    border-color: #3a4a5c;
  }
  .mini:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
  .mini.danger {
    color: var(--red);
  }

  .tag {
    display: inline-block;
    padding: 2px 8px;
    border-radius: 999px;
    font-size: 11px;
    border: 1px solid transparent;
  }
  .tag.dim {
    color: var(--text-dim);
    border-color: var(--border);
  }
  .tag.blue {
    color: #93c5fd;
    background: rgba(59, 130, 246, 0.15);
  }
  .tag.green {
    color: #86efac;
    background: rgba(34, 197, 94, 0.15);
  }
  .tag.red {
    color: #fca5a5;
    background: rgba(239, 68, 68, 0.15);
  }
  .tag.amber {
    color: #fcd34d;
    background: rgba(245, 158, 11, 0.15);
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: 12px;
    font-size: 12px;
    color: var(--text-dim);
  }
  .field input,
  .field select {
    padding: 8px 10px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--bg-elev);
    color: var(--text);
    font-size: 13px;
    transition: border-color 0.15s, box-shadow 0.15s;
  }
  .field input:hover,
  .field select:hover {
    border-color: var(--border-hover, #4b5563);
  }
  .field input:focus,
  .field select:focus {
    outline: none;
    border-color: var(--accent);
    box-shadow: 0 0 0 2px color-mix(in srgb, var(--accent) 25%, transparent);
  }
  .field input[type='number']::-webkit-inner-spin-button,
  .field input[type='number']::-webkit-outer-spin-button {
    -webkit-appearance: none;
    margin: 0;
  }
  .field input[type='number'] {
    -moz-appearance: textfield;
  }
  .seg {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 4px;
    padding: 3px;
    border-radius: 9px;
    border: 1px solid var(--border);
    background: var(--bg-elev);
  }
  .seg-btn {
    padding: 6px 0;
    border: 0;
    border-radius: 6px;
    background: transparent;
    color: var(--text-dim);
    font-size: 13px;
    cursor: pointer;
    transition: background 0.15s, color 0.15s;
  }
  .seg-btn:hover {
    color: var(--text);
  }
  .seg-btn.active {
    background: var(--accent);
    color: #fff;
    font-weight: 600;
  }
  .row-inline {
    display: flex;
    gap: 6px;
  }
  .row-inline input {
    flex: 1;
    min-width: 0;
  }

  .modal-back {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.55);
    backdrop-filter: blur(3px);
    display: grid;
    place-items: center;
    z-index: 20;
    padding: 30px;
  }
  .modal {
    width: min(920px, 100%);
    max-height: 86vh;
    display: flex;
    flex-direction: column;
    background: var(--bg-panel);
    border: 1px solid var(--border);
    border-radius: 14px;
    overflow: hidden;
    box-shadow: 0 24px 70px rgba(0, 0, 0, 0.55);
  }
  .modal-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 14px 16px;
    border-bottom: 1px solid var(--border);
  }
  .modal-head h2 {
    margin: 0;
    font-size: 14px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .modal-body {
    padding: 16px;
    overflow: auto;
  }
  .modal-body section {
    margin-bottom: 18px;
    padding-bottom: 16px;
    border-bottom: 1px solid var(--border);
  }
  .modal-body section:last-child {
    margin-bottom: 0;
    padding-bottom: 0;
    border-bottom: 0;
  }
  .modal-body h3 {
    margin: 0 0 8px;
    font-size: 13px;
    color: var(--text-dim);
    font-weight: 600;
  }
  .sec-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 8px;
  }
  .sec-head h3 {
    margin: 0;
  }
  .kv {
    display: grid;
    grid-template-columns: 64px 1fr;
    gap: 6px 12px;
    font-size: 13px;
  }
  .kf-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin: 12px 0 6px;
    font-size: 12px;
  }
  .kf-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    max-height: 132px;
    overflow: auto;
    padding: 8px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 8px;
  }
  .kf {
    padding: 1px 6px;
    border-radius: 6px;
    border: 1px solid var(--border);
    background: var(--bg-elev);
    color: var(--text-dim);
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }
  .kv span {
    color: var(--text-dim);
  }
  .hint {
    margin: 8px 0 0;
    font-size: 12px;
    color: var(--text-dim);
  }
  .dim {
    color: var(--text-dim);
  }
  .break {
    word-break: break-all;
  }
  .bad-text {
    color: var(--red);
  }
  .verdict {
    padding: 8px 12px;
    border-radius: 8px;
    font-size: 13px;
    margin-bottom: 10px;
  }
  .verdict.pass {
    background: rgba(34, 197, 94, 0.12);
    color: #86efac;
  }
  .verdict.fail {
    background: rgba(239, 68, 68, 0.12);
    color: #fca5a5;
  }
  .spec-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
    margin: 10px 0;
  }
  .spec-item {
    display: flex;
    align-items: baseline;
    gap: 8px;
    padding: 8px 10px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 8px;
    font-size: 12px;
  }
  .spec-item.bad {
    background: rgba(239, 68, 68, 0.08);
    border-color: rgba(239, 68, 68, 0.45);
  }
  .spec-name {
    color: var(--text-dim);
    min-width: 40px;
  }
  .spec-val {
    flex: 1;
    line-height: 1.5;
  }
  .spec-state {
    color: var(--green);
  }
  .spec-state.bad {
    color: var(--red);
  }
  .rlabel {
    color: var(--text-dim);
    flex-shrink: 0;
  }
  .rules {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .rules li {
    display: flex;
    gap: 8px;
    align-items: flex-start;
    font-size: 13px;
  }
  .rmsg {
    color: var(--text);
    line-height: 1.5;
  }
  pre {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 10px;
    overflow: auto;
    font-size: 12px;
    color: #fca5a5;
    white-space: pre-wrap;
  }

  .clip-modal {
    width: min(520px, 100%);
  }
  .tc-modal {
    width: min(760px, 100%);
  }
  .aac-modal {
    width: min(560px, 100%);
  }
  .form-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0 18px;
    margin-top: 4px;
  }
  .form-grid .field {
    margin-bottom: 10px;
  }
  .form-group {
    margin-bottom: 14px;
  }
  .form-cap {
    display: block;
    margin-bottom: 8px;
    padding-left: 8px;
    border-left: 3px solid var(--accent);
    font-size: 12px;
    font-weight: 600;
    color: var(--text);
    line-height: 1.2;
  }
  .clip-form {
    display: flex;
    gap: 12px;
    margin-top: 12px;
  }
  .clip-form .field {
    flex: 1;
    margin-bottom: 8px;
  }
  .clip-actions {
    display: flex;
    gap: 8px;
    margin-top: 14px;
    padding-top: 12px;
    border-top: 1px solid var(--border);
  }
  .kind {
    margin-left: 6px;
    padding: 1px 6px;
    border-radius: 999px;
    font-size: 10px;
    color: #93c5fd;
    background: rgba(59, 130, 246, 0.15);
  }

  .toast {
    position: fixed;
    bottom: 22px;
    left: 50%;
    transform: translateX(-50%);
    background: var(--bg-elev);
    border: 1px solid var(--border);
    color: var(--text);
    padding: 10px 16px;
    border-radius: 10px;
    font-size: 13px;
    box-shadow: 0 8px 30px rgba(0, 0, 0, 0.4);
    z-index: 30;
  }
</style>
