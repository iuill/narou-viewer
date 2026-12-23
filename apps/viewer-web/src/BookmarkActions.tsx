type Props = {
  deleting: boolean;
  onDelete: () => void;
  onOpen: () => void;
};

export function BookmarkActions({ deleting, onDelete, onOpen }: Props) {
  return (
    <div className="bookmark-actions">
      <button className="btn btn--danger" disabled={deleting} onClick={onDelete} type="button">
        削除
      </button>
      <button className="btn" onClick={onOpen} type="button">
        開く
      </button>
    </div>
  );
}
