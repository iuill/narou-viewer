package extraction

const (
	JobStatusQueued       = "queued"
	JobStatusRunning      = "running"
	JobStatusPausing      = "pausing"
	JobStatusPaused       = "paused"
	JobStatusInterrupted  = "interrupted"
	JobStatusCanceled     = "canceled"
	JobStatusCompleted    = "completed"
	JobStatusFailed       = "failed"
	JobStatusIncompatible = "incompatible"
)

func IsActiveJobStatus(status string) bool {
	switch status {
	case JobStatusQueued, JobStatusRunning, JobStatusPausing:
		return true
	default:
		return false
	}
}

type ActiveWorker struct {
	WorkerIndex       int    `json:"workerIndex" yaml:"worker_index"`
	BatchIndex        int    `json:"batchIndex" yaml:"batch_index"`
	StartEpisodeIndex string `json:"startEpisodeIndex" yaml:"start_episode_index"`
	EndEpisodeIndex   string `json:"endEpisodeIndex" yaml:"end_episode_index"`
	Phase             string `json:"phase" yaml:"phase"`
}

// StageProgress is a display-only count for the current operation.
type StageProgress struct {
	Completed int `json:"completed" yaml:"completed"`
	Total     int `json:"total" yaml:"total"`
}

// StageDurations holds elapsed milliseconds by display operation.
type StageDurations map[string]int64

type Job struct {
	JobID                     string         `json:"jobId"`
	RequestedUpToEpisodeIndex string         `json:"requestedUpToEpisodeIndex"`
	TargetEpisodeNumber       int            `json:"targetEpisodeNumber,omitempty"`
	LoadedEpisodeCount        *int           `json:"loadedEpisodeCount,omitempty"`
	ProfileID                 *string        `json:"profileId"`
	ProfileLabel              *string        `json:"profileLabel"`
	GenerationMode            string         `json:"generationMode"`
	GenerationStrategy        string         `json:"generationStrategy"`
	ModelID                   *string        `json:"modelId"`
	Status                    string         `json:"status"`
	Progress                  *int           `json:"progress,omitempty"`
	ProgressStage             *string        `json:"progressStage,omitempty"`
	StageProgress             *StageProgress `json:"stageProgress,omitempty"`
	StageDurationsMs          StageDurations `json:"stageDurationsMs,omitempty"`
	CurrentBatchIndex         *int           `json:"currentBatchIndex,omitempty"`
	BatchCount                *int           `json:"batchCount,omitempty"`
	CompletedBatchCount       *int           `json:"completedBatchCount,omitempty"`
	GeneratedCharacterCount   *int           `json:"generatedCharacterCount,omitempty"`
	GeneratedTermCount        *int           `json:"generatedTermCount,omitempty"`
	ActiveWorkers             []ActiveWorker `json:"activeWorkers,omitempty"`
	CreatedAt                 string         `json:"createdAt"`
	StartedAt                 *string        `json:"startedAt"`
	FinishedAt                *string        `json:"finishedAt"`
	ErrorMessage              *string        `json:"errorMessage"`
}

type jobDocument struct {
	SchemaVersion             int            `yaml:"schema_version"`
	Revision                  int            `yaml:"revision"`
	JobID                     string         `yaml:"job_id"`
	NovelID                   string         `yaml:"novel_id"`
	RequestedUpToEpisodeIndex string         `yaml:"requested_up_to_episode_index"`
	TargetEpisodeNumber       int            `yaml:"target_episode_number,omitempty"`
	LoadedEpisodeCount        *int           `yaml:"loaded_episode_count,omitempty"`
	ProfileID                 *string        `yaml:"profile_id"`
	ProfileLabel              *string        `yaml:"profile_label"`
	GenerationMode            string         `yaml:"generation_mode"`
	GenerationStrategy        string         `yaml:"generation_strategy,omitempty"`
	ModelID                   *string        `yaml:"model_id"`
	Status                    string         `yaml:"status"`
	Progress                  *int           `yaml:"progress,omitempty"`
	ProgressStage             *string        `yaml:"progress_stage,omitempty"`
	StageProgress             *StageProgress `yaml:"stage_progress,omitempty"`
	StageDurationsMs          StageDurations `yaml:"stage_durations_ms,omitempty"`
	CurrentBatchIndex         *int           `yaml:"current_batch_index,omitempty"`
	BatchCount                *int           `yaml:"batch_count,omitempty"`
	CompletedBatchCount       *int           `yaml:"completed_batch_count,omitempty"`
	GeneratedCharacterCount   *int           `yaml:"generated_character_count,omitempty"`
	GeneratedTermCount        *int           `yaml:"generated_term_count,omitempty"`
	ActiveWorkers             []ActiveWorker `yaml:"active_workers,omitempty"`
	CreatedAt                 string         `yaml:"created_at"`
	StartedAt                 *string        `yaml:"started_at"`
	FinishedAt                *string        `yaml:"finished_at"`
	ErrorMessage              *string        `yaml:"error_message"`
}

type jobsIndexDocument struct {
	SchemaVersion int      `yaml:"schema_version"`
	Revision      int      `yaml:"revision"`
	NovelID       string   `yaml:"novel_id"`
	ActiveJobID   *string  `yaml:"active_job_id"`
	JobIDs        []string `yaml:"job_ids"`
}

type JobWithNovel struct {
	NovelID string
	Job     Job
}

type NovelStatePruneResult struct {
	ProfileDeleted     bool
	EventsDeleted      bool
	TermProfileDeleted bool
	JobsDeleted        int
	JobIndexDeleted    bool
	CheckpointsDeleted int
}
