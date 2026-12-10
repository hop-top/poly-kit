package job

import (
	"context"

	"hop.top/kit/go/runtime/domain"
)

// JobEvent is the payload published for job lifecycle events.
type JobEvent struct {
	JobID    string `json:"job_id"`
	Queue    string `json:"queue"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	WorkerID string `json:"worker_id,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Event topic constants. Each is a four-segment
// source.category.object.action topic that passes bus.ValidateTopic.
const (
	TopicCreated       = "kit.runtime.job.created"
	TopicClaimed       = "kit.runtime.job.claimed"
	TopicSucceeded     = "kit.runtime.job.succeeded"
	TopicFailed        = "kit.runtime.job.failed"
	TopicTimeout       = "kit.runtime.job.timed_out"
	TopicRetried       = "kit.runtime.job.retried"
	TopicCancelled     = "kit.runtime.job.canceled"
	TopicStaleReleased = "kit.runtime.job.stale_released"
	TopicDeadLetter    = "kit.runtime.job.dead_lettered"
	TopicHeartbeat     = "kit.runtime.job.heartbeat_recorded"
)

// EventSource is the source string engines pass to
// domain.EventPublisher.Publish for job lifecycle events.
const EventSource = "kit.runtime.job"

// PublishEvent publishes a JobEvent for j on topic. It is a no-op when
// pub is nil. Lifecycle events are fire-and-forget: a publisher error
// never fails or rolls back the operation that raised the event. errMsg
// is carried in JobEvent.Error (empty for non-failure events).
func PublishEvent(
	ctx context.Context, pub domain.EventPublisher, topic string,
	j Job, errMsg string,
) {
	if pub == nil {
		return
	}
	_ = pub.Publish(ctx, topic, EventSource, JobEvent{
		JobID:    j.ID,
		Queue:    j.Queue,
		Type:     j.Type,
		Status:   string(j.Status),
		WorkerID: j.ClaimedBy,
		Error:    errMsg,
	})
}
