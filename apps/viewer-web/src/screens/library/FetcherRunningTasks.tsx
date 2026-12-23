import { progressTone } from "../../shared/ui";
import {
  type FetcherTask,
  formatFetcherTask,
  formatFetcherTaskProgress,
  formatFetcherTaskStepProgress,
  getFetcherTaskProgressValue,
  hasFetcherTaskDeterminateProgress
} from "../../features/fetcher/model";

export function FetcherRunningTasks({ tasks }: { tasks: FetcherTask[] }) {
  return (
    <div className="queue-card-block">
      <strong>実行中</strong>
      {tasks.length === 0 ? <p>タスクなし</p> : tasks.map((task, index) => (
        <div key={task.id || index}>
          <p>{formatFetcherTask(task)}</p>
          <div className="queue-inline-progress">
            <div
              aria-hidden="true"
              data-tone={progressTone(task.status)}
              className={`progress ${hasFetcherTaskDeterminateProgress(task) ? "" : "indeterminate"}`}
            >
              <span style={{ width: `${getFetcherTaskProgressValue(task)}%` }} />
            </div>
            <div className="queue-inline-progress-copy">
              <strong>{formatFetcherTaskProgress(task)}</strong>
              <span>{formatFetcherTaskStepProgress(task) ?? task.message ?? "進捗情報なし"}</span>
            </div>
          </div>
        </div>
      ))}
    </div>
  );
}
