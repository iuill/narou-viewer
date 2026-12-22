import { useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { ReaderExtractionTabs, type StoryGuideTab } from "../ReaderExtractionTabs";
import { ReaderSettingsSwitch } from "../ReaderSettingsPanel";
import { StatusTag, progressTone } from "../shared/ui";
import "../styles/index.css";
import "./gallery.css";

const states = [
  ["queued", "待機中"], ["running", "実行中"], ["completed", "完了"], ["paused", "一時停止"],
  ["interrupted", "中断"], ["failed", "失敗"], ["canceled", "中止"], ["partial", "一部保存"]
] as const;

function UiGallery() {
  const [tab, setTab] = useState<StoryGuideTab>("characters");
  const [filter, setFilter] = useState("すべて");
  const [mode, setMode] = useState("縦書き");
  const [show, setShow] = useState(true);
  const dialog = useRef<HTMLDialogElement>(null);
  return (
    <main className="gallery">
      <header>
        <h1>UI 部品見本</h1>
        <label>テーマ <select onChange={(event) => { document.documentElement.dataset.theme = event.target.value; }}>
          <option value="classic">クラシック</option><option value="paper">和紙</option>
          <option value="forest">森林</option><option value="ocean">深海</option><option value="midnight">ミッドナイト</option>
        </select></label>
      </header>
      <section>
        <h2>操作</h2>
        <div className="gallery-row">
          <button className="btn btn--primary" type="button" onClick={() => dialog.current?.showModal()}>確認を開く</button>
          <button className="btn btn--tonal" type="button">推奨</button>
          <button className="btn" type="button">標準</button>
          <button className="btn btn--quiet" type="button">控えめ</button>
          <button className="btn btn--danger" type="button">削除</button>
          <button className="icon-btn" aria-label="閉じる" type="button">×</button>
          <button className="btn" type="button" disabled>無効</button>
          <button className="btn" type="button" disabled aria-busy="true">保存中…</button>
        </div>
      </section>
      <section>
        <h2>表示の切替</h2>
        <ReaderExtractionTabs activeView={tab} onChange={setTab} />
        <div id="guide-content" role="tabpanel" aria-labelledby={`guide-tab-${tab}`}>
          {tab === "characters" ? "人物一覧" : tab === "terms" ? "用語一覧" : "作品の地図"}
        </div>
        <div className="gallery-row">組み方向
          <div className="segmented mode-toggle">
            {["縦書き", "横書き"].map((value) =>
              <button type="button" key={value} aria-pressed={mode === value} onClick={() => setMode(value)}>{value}</button>
            )}
          </div>
        </div>
        <ReaderSettingsSwitch checked={show} onChange={setShow} label="進捗を表示" />
      </section>
      <section>
        <h2>状態と進捗</h2>
        <div className="gallery-row">状態で絞り込み
          {["すべて", "実行中", "失敗"].map((value) =>
            <button key={value} type="button" className="filter-chip" aria-pressed={filter === value} onClick={() => setFilter(value)}>{value}</button>
          )}
        </div>
        <div className="gallery-row">
          {states.map(([status, label]) => (filter === "すべて" || label === filter) &&
            <StatusTag key={status} status={status}>{label}</StatusTag>
          )}
        </div>
        {show && <>
          <span>48 / 120 話（40%）</span>
          <div className="progress" data-tone={progressTone(filter === "失敗" ? "failed" : "running")} aria-hidden="true"><span style={{ width: "40%" }} /></div>
          <span>処理中…</span>
          <div className="progress indeterminate" aria-hidden="true"><span /></div>
        </>}
      </section>
      <section>
        <h2>重なる面</h2>
        <div className="gallery-row">
          <div className="overlay overlay--menu">メニュー</div>
          <div className="overlay overlay--popover">ポップオーバー</div>
          <div className="overlay overlay--reader">読書パネル</div>
        </div>
      </section>
      <dialog className="overlay overlay--dialog" ref={dialog} aria-label="確認の見本">
        <p>見本のため、変更は保存されません。</p>
        <form className="gallery-row" method="dialog">
          <button type="submit" className="btn">キャンセル</button>
          <button type="submit" className="btn btn--primary">保存</button>
        </form>
      </dialog>
    </main>
  );
}

const root = document.getElementById("root");
if (import.meta.env.DEV && root) createRoot(root).render(<UiGallery />);
