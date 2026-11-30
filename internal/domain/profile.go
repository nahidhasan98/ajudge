package domain

import "time"

// Profile is a user's public page: who they are and what they solved.
type Profile struct {
	Username    string
	FullName    string
	JoinedAt    time.Time
	Rank        int // by problems solved; 0 when nothing is solved yet
	Solved      int // distinct problems accepted
	Tried       int // distinct problems submitted to
	Submissions int
	Accepted    int
	Verdicts    map[VerdictStatus]int
	Judges      []JudgeSolved // most solved first
	Activity    []DayCount    // days with at least one submission, oldest first
}

// JudgeSolved counts problems solved on one judge.
type JudgeSolved struct {
	OJ     string
	Solved int
}

// DayCount is the number of submissions made on one calendar day.
type DayCount struct {
	Day   string // YYYY-MM-DD in the viewer's time zone
	Count int
}

// ActivityDays is how far back a profile's activity calendar goes.
const ActivityDays = 371 // 53 weeks

// LeaderboardFilter selects one page of the leaderboard.
type LeaderboardFilter struct {
	OJ     string // empty: all judges
	Limit  int
	Offset int
}

// LeaderboardEntry is one ranked user.
type LeaderboardEntry struct {
	Rank     int
	Username string
	FullName string
	Solved   int
}

// Leaderboard is one page plus the number of ranked users.
type Leaderboard struct {
	Total int
	Items []LeaderboardEntry
}

// JudgeTotal is how much of a judge AJudge users have solved.
type JudgeTotal struct {
	OJ       string
	Problems int
	Users    int
}
