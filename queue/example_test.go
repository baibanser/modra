package queue_test

import (
	"fmt"
	"time"

	"github.com/modra-framework/modra/queue"
)

func ExampleJob() {
	job := queue.Job{
		Name:        "send-email",
		Queue:       queue.DefaultQueue,
		MaxAttempts: queue.DefaultMaxAttempts,
		Timeout:     time.Minute,
	}
	fmt.Println(job.Name, job.Queue, job.MaxAttempts, job.Timeout)
	// Output: send-email default 5 1m0s
}
