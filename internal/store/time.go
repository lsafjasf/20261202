package store

import "time"

func nowString() string {
	return time.Now().Format(time.RFC3339)
}
