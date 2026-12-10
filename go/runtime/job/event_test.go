package job_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/runtime/bus"
	"hop.top/kit/go/runtime/job"
)

func TestTopicsAreValidBusTopics(t *testing.T) {
	topics := map[string]string{
		"TopicCreated":       job.TopicCreated,
		"TopicClaimed":       job.TopicClaimed,
		"TopicSucceeded":     job.TopicSucceeded,
		"TopicFailed":        job.TopicFailed,
		"TopicTimeout":       job.TopicTimeout,
		"TopicRetried":       job.TopicRetried,
		"TopicCancelled":     job.TopicCancelled,
		"TopicStaleReleased": job.TopicStaleReleased,
		"TopicDeadLetter":    job.TopicDeadLetter,
		"TopicHeartbeat":     job.TopicHeartbeat,
	}
	seen := map[string]string{}
	for name, topic := range topics {
		require.NoError(t, bus.ValidateTopic(bus.Topic(topic)), name)
		assert.Contains(t, topic, job.EventSource+".", name)
		if prev, dup := seen[topic]; dup {
			t.Errorf("%s and %s share topic %q", name, prev, topic)
		}
		seen[topic] = name
	}
}
