export function AiSendConfirmation({
  sends, models, imageCount, estimatedImageCost, note
}: {
  sends: readonly { content: string; destination: string }[];
  models?: readonly { kind: "text" | "image"; modelId?: string }[];
  imageCount?: number;
  estimatedImageCost?: string;
  note?: string;
}) {
  return (
    <section aria-label="送信内容と料金の確認" className="reader-panel-card reader-panel-card--compact memo-editor">
      <strong>送信内容と料金の確認</strong>
      <ul>{sends.map(({ content, destination }) => <li key={content}>{content}を{destination}に送信</li>)}</ul>
      {models?.map(({ kind, modelId }) => modelId ? <p key={kind}>{kind === "text" ? "テキストモデル" : "画像モデル"} {modelId}</p> : null)}
      {imageCount !== undefined ? <p>画像を {imageCount} 枚生成します。</p> : null}
      {estimatedImageCost ? <p>画像の目安料金 {estimatedImageCost}</p> : null}
      <p>利用料金がかかる場合があります。</p>
      {note ? <p>{note}</p> : null}
    </section>
  );
}
