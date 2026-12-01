package store

import "time"

func timeNow() time.Time { return time.Now().UTC() }

func nowString() string {
	return timeNow().Format(time.RFC3339)
}
