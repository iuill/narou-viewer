import { useTabs } from "./shared/ui";

const guideTabs = [
  ["characters", "人物"],
  ["terms", "用語"],
  ["world-map", "地図"]
] as const;

export type StoryGuideTab = typeof guideTabs[number][0];

type Props = {
  activeView: StoryGuideTab;
  onChange: (view: StoryGuideTab) => void;
};

export function ReaderExtractionTabs({ activeView, onChange }: Props) {
  const tabs = useTabs(activeView);
  return (
    <div className="tabs reader-extraction-tabs" aria-label="作品ガイドの表示" role="tablist" {...tabs.listProps}>
      {guideTabs.map(([view, label]) => (
        <button
          {...tabs.tabProps(view)}
          id={`guide-tab-${view}`}
          aria-controls="guide-content"
          key={view}
          onClick={() => onChange(view)}
          type="button"
        >
          {label}
        </button>
      ))}
    </div>
  );
}
