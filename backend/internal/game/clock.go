package game

import (
	"time"
)

var JST = time.FixedZone("Asia/Tokyo", 9*3600)

func Day(t time.Time) string { return t.In(JST).Format("2006-01-02") }
