import { useEffect, useRef, useState } from "react";
import {
  type WorldMapPreview,
  type WorldMapSession,
  type WorldMapStyle,
  getWorldMap,
  listWorldMaps,
  previewWorldMap,
  saveWorldMapPrompt,
  startWorldMap,
  worldMapStyles
} from "./api";

const statusLabels = {
  spec_running: "地理情報を調べています…",
  prompt_running: "プロンプトを作っています…",
  prompt_ready: "プロンプトを作成しました",
  failed: "生成に失敗しました",
  interrupted: "生成が中断されました"
};

const relationLabels: Record<string, string> = {
  north_of: "の北", adjacent: "と隣接", across_sea: "の対岸",
  on_route: "への経路上", inside: "の中", distance: "との距離"
};

export function WorldMapPanel({
  novelId,
  episodeIndex,
  onBack,
  onOpenTerms,
  onDirtyChange
}: {
  novelId: string;
  episodeIndex: string;
  onBack: () => void;
  onOpenTerms: () => void;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const [includeCurrent, setIncludeCurrent] = useState(false);
  const [searchOnly, setSearchOnly] = useState(false);
  const [style, setStyle] = useState<WorldMapStyle>("parchment");
  const [preview, setPreview] = useState<WorldMapPreview | null>(null);
  const [previewError, setPreviewError] = useState("");
  const [history, setHistory] = useState<WorldMapSession[]>([]);
  const [session, setSession] = useState<WorldMapSession | null>(null);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [copyNotice, setCopyNotice] = useState("");
  const textarea = useRef<HTMLTextAreaElement>(null);
  const latestPrompt = session?.prompts.at(-1);
  const dirty = latestPrompt !== undefined && draft !== latestPrompt.text;
  const running = session?.status === "spec_running" || session?.status === "prompt_running";

  useEffect(() => {
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);

  useEffect(() => {
    const controller = new AbortController();
    setPreview(null);
    setPreviewError("");
    void previewWorldMap(novelId, episodeIndex, includeCurrent, controller.signal).then(
      (next) => { if (!controller.signal.aborted) setPreview(next); },
      (failure: unknown) => { if (!controller.signal.aborted) setPreviewError(message(failure)); }
    );
    return () => controller.abort();
  }, [novelId, episodeIndex, includeCurrent]);

  useEffect(() => {
    const controller = new AbortController();
    void listWorldMaps(novelId, controller.signal).then(
      (result) => { if (!controller.signal.aborted) setHistory(result.sessions); },
      (failure: unknown) => { if (!controller.signal.aborted) setError(message(failure)); }
    );
    return () => controller.abort();
  }, [novelId]);

  useEffect(() => {
    if (!session || !running) return;
    const controller = new AbortController();
    const timer = window.setTimeout(async () => {
      try {
        const next = await getWorldMap(novelId, session.sessionId, controller.signal);
        if (!controller.signal.aborted) {
          setSession(next);
          setDraft(next.prompts.at(-1)?.text ?? "");
          setHistory((items) => items.map((item) => item.sessionId === next.sessionId ? next : item));
        }
      } catch (failure) {
        if (!controller.signal.aborted) setError(message(failure));
      }
    }, 1200);
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [novelId, session, running]);

  const places = new Set([...(session?.spec?.regions ?? []), ...(session?.spec?.places ?? [])].map(
    (place) => `${place.name}（根拠: ${place.evidenceEpisodes.map((number) => `第${number}話`).join("、")}）`
  ));
  const relations = new Set((session?.spec?.relations ?? []).map(
    (relation) => `${relation.from} → ${relation.to}${relationLabels[relation.type]}${relation.detail ? `（${relation.detail}）` : ""}${relation.confidence === "low" ? "［不確か］" : ""}`
  ));

  function loadSession(next: WorldMapSession | null) {
    setSession(next);
    setDraft(next?.prompts.at(-1)?.text ?? "");
    setCopyNotice("");
    setError("");
  }

  function mayReplaceDraft() {
    return !dirty || window.confirm("保存していないプロンプトの変更を破棄しますか？");
  }

  function historyWarning(item: WorldMapSession) {
    if (!preview) return "境界未確認";
    return item.boundaryEpisodeNumber > preview.boundaryEpisodeNumber ? "境界より先" : "";
  }

  function chooseSession(sessionId: string) {
    const next = history.find((item) => item.sessionId === sessionId) ?? null;
    if (next && next.sessionId === session?.sessionId) return;
    if (next && historyWarning(next)) {
      const notice = preview
        ? "現在のネタバレ境界より先の情報を含む可能性があります。"
        : "現在のネタバレ境界を確認できていません。";
      if (!window.confirm(`第${next.boundaryEpisodeNumber}話までの生成結果です。${notice}開きますか？`)) return;
    }
    if (mayReplaceDraft()) loadSession(next);
  }

  async function start() {
    if (!preview || !mayReplaceDraft()) return;
    setBusy(true);
    setError("");
    try {
      const next = await startWorldMap(novelId, episodeIndex, preview.boundaryEpisodeIndex, style, !preview.termsReady && searchOnly);
      loadSession(next);
      setHistory((items) => [next, ...items]);
    } catch (failure) {
      setError(message(failure));
    } finally {
      setBusy(false);
    }
  }

  async function save() {
    if (!session || !latestPrompt) return;
    setBusy(true);
    setError("");
    try {
      const saved = await saveWorldMapPrompt(novelId, session.sessionId, draft, latestPrompt.version);
      loadSession(saved);
      setHistory((items) => items.map((item) => item.sessionId === saved.sessionId ? saved : item));
    } catch (failure) {
      setError(message(failure));
    } finally {
      setBusy(false);
    }
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(draft);
      setCopyNotice("コピーしました。");
    } catch {
      textarea.current?.focus();
      textarea.current?.select();
      setCopyNotice("プロンプトを選択しました。ブラウザのコピー操作でコピーできます。");
    }
  }

  return (
    <>
      <div className="reader-actions">
        <button type="button" onClick={() => { if (mayReplaceDraft()) onBack(); }}>作品メモへ</button>
      </div>
      <section className="reader-panel-card memo-editor">
        <h3>地図用プロンプトを作る</h3>
        <label>
          <span><input type="checkbox" checked={includeCurrent} onChange={(event) => { setIncludeCurrent(event.target.checked); setSearchOnly(false); }} /> 現在話を含める</span>
        </label>
        {preview ? <p>ネタバレ境界は第{preview.boundaryEpisodeNumber}話までです。</p> : (
          <p role={previewError ? "alert" : "status"}>{previewError || "ネタバレ境界を確認中…"}</p>
        )}
        {preview && !preview.termsReady ? (
          <>
            <p>{preview.termsProcessedThrough ? `用語抽出は第${preview.termsProcessedThrough}話までです。` : "この範囲の用語抽出はまだありません。"}</p>
            <div className="reader-actions">
              <button type="button" onClick={() => { if (mayReplaceDraft()) onOpenTerms(); }}>用語抽出を開く</button>
            </div>
            <label>
              <span><input type="checkbox" checked={searchOnly} onChange={(event) => setSearchOnly(event.target.checked)} /> 本文検索だけで続ける</span>
            </label>
            <p>本文検索だけで進めると、地名や位置関係の精度が下がる場合があります。</p>
          </>
        ) : null}
        <label>
          画風
          <select value={style} onChange={(event) => setStyle(event.target.value as WorldMapStyle)}>
            {Object.entries(worldMapStyles).map(([id, label]) => <option value={id} key={id}>{label}</option>)}
          </select>
        </label>
        <p>生成すると、境界内の本文の一部と用語が設定先の AI provider に送信されます。検索ツールは最大{preview?.toolLimit ?? 20}回使います。AI の利用料金が発生する場合があります。モデルの知識により、境界外の情報が混ざる可能性があります。</p>
        <div className="reader-actions">
          <button type="button" disabled={busy || running || !preview || (!preview.termsReady && !searchOnly)} onClick={() => void start()}>
            地理情報とプロンプトを生成
          </button>
        </div>
      </section>
      {history.length ? (
        <label className="reader-panel-card memo-editor">
          生成履歴
          <select disabled={busy} value={session?.sessionId ?? ""} onChange={(event) => chooseSession(event.target.value)}>
            <option value="">選択する</option>
            {history.map((item) => {
              const warning = historyWarning(item);
              return (
                <option key={item.sessionId} value={item.sessionId}>{warning ? `${warning}・` : ""}第{item.boundaryEpisodeNumber}話まで・{worldMapStyles[item.stylePreset]}・{statusLabels[item.status]}</option>
              );
            })}
          </select>
        </label>
      ) : null}
      {error ? <p role="alert">{error}</p> : null}
      {running && error ? <button type="button" onClick={() => { setError(""); if (session) setSession({ ...session }); }}>生成状況を再取得</button> : null}
      {session ? (
        <section className="reader-panel-card memo-editor">
          <p role="status">第{session.boundaryEpisodeNumber}話まで・{statusLabels[session.status]}</p>
          {session.error ? <p role="alert">{session.error}</p> : null}
          {session.spec ? (
            <>
              <h3>{session.spec.worldName || "地理情報"}</h3>
              {places.size ? <ul>{[...places].map((place) => <li key={place}>{place}</li>)}</ul> : <p>地名を確認できませんでした。</p>}
              {relations.size ? <ul>{[...relations].map((relation) => <li key={relation}>{relation}</li>)}</ul> : null}
              {[...new Set(session.spec.uncertain)].map((note) => <p key={note}>{note}</p>)}
            </>
          ) : null}
          {latestPrompt ? (
            <>
              <label>
                プロンプト（版 {latestPrompt.version}）
                <textarea rows={7} ref={textarea} value={draft} disabled={busy} onChange={(event) => setDraft(event.target.value)} />
              </label>
              <div className="reader-actions">
                <button type="button" disabled={busy || !dirty || !draft.trim()} onClick={() => void save()}>新しい版として保存</button>
                <button type="button" onClick={() => void copy()}>プロンプトをコピー</button>
              </div>
              {copyNotice ? <p role="status">{copyNotice}</p> : null}
            </>
          ) : null}
        </section>
      ) : null}
    </>
  );
}

function message(failure: unknown) {
  return failure instanceof Error ? failure.message : "地図用プロンプトを取得できませんでした。";
}
