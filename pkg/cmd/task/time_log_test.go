package task

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/isaacrowntree/clickup-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	require.NoError(t, err)
	return loc
}

func TestParseTimeOfDay(t *testing.T) {
	valid := map[string][2]int{
		"09:00": {9, 0},
		"9:05":  {9, 5},
		"00:00": {0, 0},
		"13:30": {13, 30},
		"23:59": {23, 59},
	}
	for in, want := range valid {
		h, m, err := parseTimeOfDay(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, [2]int{h, m}, in)
	}

	for _, in := range []string{"", "9", "24:00", "09:60", "9am", "09:00:00", "-1:00", "ab:cd"} {
		_, _, err := parseTimeOfDay(in)
		require.Error(t, err, in)
		assert.Contains(t, err.Error(), "expected HH:MM", in)
	}
}

func TestLoadTimeLogLocation(t *testing.T) {
	loc, err := loadTimeLogLocation("")
	require.NoError(t, err)
	assert.Equal(t, time.Local, loc)

	loc, err = loadTimeLogLocation("Africa/Cairo")
	require.NoError(t, err)
	assert.Equal(t, "Africa/Cairo", loc.String())

	_, err = loadTimeLogLocation("Mars/Olympus_Mons")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `invalid timezone "Mars/Olympus_Mons"`)
}

func TestTimeLogStart(t *testing.T) {
	cairo := mustLoc(t, "Africa/Cairo")
	day, err := resolveTimeLogDate("2025-01-15", cairo, time.Now())
	require.NoError(t, err)

	// Cairo is UTC+2 in January.
	start, err := timeLogStart(day, "13:30")
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 1, 15, 11, 30, 0, 0, time.UTC).UnixMilli(), start.UnixMilli())

	start, err = timeLogStart(day, "")
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 1, 15, 7, 0, 0, 0, time.UTC).UnixMilli(), start.UnixMilli(), "default is 09:00 in the zone")

	_, err = timeLogStart(day, "25:00")
	require.Error(t, err)
}

func TestResolveTimeLogDate_TodayIsTodayInTheZone(t *testing.T) {
	// 23:30 UTC on the 15th is already the 16th in Tokyo.
	now := time.Date(2025, 1, 15, 23, 30, 0, 0, time.UTC)
	day, err := resolveTimeLogDate("", mustLoc(t, "Asia/Tokyo"), now)
	require.NoError(t, err)
	assert.Equal(t, "2025-01-16", day.Format("2006-01-02"))

	_, err = resolveTimeLogDate("15/01/2025", time.UTC, now)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expected YYYY-MM-DD")
}

// timeEntryRecorder serves POST team/12345/time_entries, recording each body
// and handing back sequential entry ids.
type timeEntryRecorder struct {
	mu     sync.Mutex
	bodies []map[string]any
}

func (rec *timeEntryRecorder) register(tf *testutil.TestFactory) {
	tf.HandleFunc("team/12345/time_entries", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		rec.mu.Lock()
		rec.bodies = append(rec.bodies, body)
		n := len(rec.bodies)
		rec.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-RateLimit-Remaining", "99")
		_, _ = fmt.Fprintf(w, `{"data": {"id": "entry%d"}}`, n)
	})
}

func (rec *timeEntryRecorder) starts() []int64 {
	var out []int64
	for _, b := range rec.bodies {
		out = append(out, int64(b["start"].(float64)))
	}
	return out
}

func TestTimeLog_StartAndTimezone(t *testing.T) {
	tf := testutil.NewTestFactory(t)
	rec := &timeEntryRecorder{}
	rec.register(tf)

	cmd := NewCmdTimeLog(tf.Factory)
	err := testutil.RunCommand(t, cmd, "abc123", "--duration", "45m",
		"--date", "2025-01-15", "--start", "13:30", "--timezone", "Africa/Cairo")
	require.NoError(t, err)

	require.Len(t, rec.bodies, 1)
	assert.Equal(t, []int64{time.Date(2025, 1, 15, 11, 30, 0, 0, time.UTC).UnixMilli()}, rec.starts())
	assert.EqualValues(t, 45*60*1000, rec.bodies[0]["duration"])
	out := tf.OutBuf.String()
	assert.Contains(t, out, "2025-01-15 13:30 to 14:15 EET")
	assert.Contains(t, out, "(entry entry1)")
}

func TestTimeLog_InvalidStartOrTimezone(t *testing.T) {
	cases := map[string][]string{
		"invalid start":    {"--start", "9am"},
		"invalid timezone": {"--timezone", "Nowhere/Special"},
		"invalid date":     {"--date", "2025-13-01"},
	}
	for want, extra := range cases {
		t.Run(want, func(t *testing.T) {
			tf := testutil.NewTestFactory(t)
			rec := &timeEntryRecorder{}
			rec.register(tf)

			cmd := NewCmdTimeLog(tf.Factory)
			args := append([]string{"abc123", "--duration", "1h"}, extra...)
			err := testutil.RunCommand(t, cmd, args...)
			require.Error(t, err)
			assert.Contains(t, err.Error(), want)
			assert.Empty(t, rec.bodies, "nothing should be sent")
		})
	}
}

func TestPlanBulkTimeLog_Stacking(t *testing.T) {
	cairo := mustLoc(t, "Africa/Cairo")
	at := func(day, hh, mm int) int64 {
		return time.Date(2025, 1, day, hh, mm, 0, 0, cairo).UnixMilli()
	}
	entries := []timeLogFileEntry{
		{TaskID: "t1", Duration: "2h", Date: "2025-01-15", Assignee: "111"},                       // 09:00 (first of day)
		{TaskID: "t2", Duration: "30m", Date: "2025-01-15", Assignee: "111"},                      // 11:00, stacked
		{TaskID: "t3", Duration: "1h", Date: "2025-01-15", Assignee: "222"},                       // 09:00, other assignee
		{TaskID: "t4", Duration: "1h", Date: "2025-01-15", Assignee: "111", Start: "14:00"},       // explicit
		{TaskID: "t5", Duration: "15m", Date: "2025-01-15", Assignee: "111"},                      // 15:00, after explicit
		{TaskID: "t6", Duration: "1h", Date: "2025-01-16", Assignee: "111"},                       // 09:00, new day
		{TaskID: "t7", Duration: "1h", Date: "2025-01-15", Assignee: "111", Start: "bogus"},       // skipped
		{TaskID: "t8", Duration: "10m", Date: "2025-01-15", Assignee: "111"},                      // 15:15, skip didn't advance
		{TaskID: "t9", Duration: "1h", Date: "2025-01-15", Assignee: "222", Timezone: "Bad/Zone"}, // skipped
	}
	opts := &timeLogOptions{timezone: "Africa/Cairo"}
	plans := planBulkTimeLog(entries, opts, time.Now())
	require.Len(t, plans, len(entries))

	want := map[string]int64{
		"t1": at(15, 9, 0),
		"t2": at(15, 11, 0),
		"t3": at(15, 9, 0),
		"t4": at(15, 14, 0),
		"t5": at(15, 15, 0),
		"t6": at(16, 9, 0),
		"t8": at(15, 15, 15),
	}
	for _, p := range plans {
		id := p.entry.TaskID
		if exp, ok := want[id]; ok {
			require.Empty(t, p.skip, id)
			assert.Equal(t, exp, int64(p.req.Start), "%s start", id)
			continue
		}
		assert.NotEmpty(t, p.skip, "%s should be skipped", id)
	}
	assert.Contains(t, plans[6].skip, "invalid start")
	assert.Contains(t, plans[8].skip, "invalid timezone")
}

func TestPlanBulkTimeLog_FlagDefaultsAndPerEntryTimezone(t *testing.T) {
	entries := []timeLogFileEntry{
		{TaskID: "a", Duration: "1h", Date: "2025-01-15"},
		{TaskID: "b", Duration: "1h", Date: "2025-01-15"},
		// Same date string, own zone: stacking is keyed on date + assignee, so
		// this continues from where "b" ended, as an absolute instant.
		{TaskID: "c", Duration: "1h", Date: "2025-01-15", Timezone: "Asia/Kolkata"},
		{TaskID: "d", Duration: "1h", Date: "2025-01-15", Assignee: "333", Timezone: "Asia/Kolkata"},
	}
	opts := &timeLogOptions{timezone: "UTC", start: "07:30", assignee: ""}
	plans := planBulkTimeLog(entries, opts, time.Now())

	utc := func(hh, mm int) int64 { return time.Date(2025, 1, 15, hh, mm, 0, 0, time.UTC).UnixMilli() }
	assert.Equal(t, utc(7, 30), int64(plans[0].req.Start), "--start anchors the first entry")
	assert.Equal(t, utc(8, 30), int64(plans[1].req.Start))
	assert.Equal(t, utc(9, 30), int64(plans[2].req.Start))
	assert.Equal(t, "Asia/Kolkata", plans[2].start.Location().String())
	// 07:30 in Kolkata (UTC+5:30) is 02:00 UTC.
	assert.Equal(t, utc(2, 0), int64(plans[3].req.Start))
	require.NotNil(t, plans[3].req.Assignee)
	assert.Equal(t, 333, *plans[3].req.Assignee)
}

func TestTimeLog_FromFileStacksAndReportsEntryIDs(t *testing.T) {
	tf := testutil.NewTestFactory(t)
	rec := &timeEntryRecorder{}
	rec.register(tf)

	path := filepath.Join(t.TempDir(), "entries.json")
	require.NoError(t, os.WriteFile(path, []byte(`[
		{"task_id": "t1", "duration": "1h", "date": "2025-01-15", "start": "10:00", "timezone": "Africa/Cairo"},
		{"task_id": "t2", "duration": "30m", "date": "2025-01-15", "timezone": "Africa/Cairo"}
	]`), 0o600))

	cmd := NewCmdTimeLog(tf.Factory)
	require.NoError(t, testutil.RunCommand(t, cmd, "--from-file", path))

	first := time.Date(2025, 1, 15, 8, 0, 0, 0, time.UTC).UnixMilli()
	assert.Equal(t, []int64{first, first + time.Hour.Milliseconds()}, rec.starts())
	out := tf.OutBuf.String()
	assert.Contains(t, out, "(entry entry1)")
	assert.Contains(t, out, "(entry entry2)")
	assert.Contains(t, out, "2025-01-15 11:00 to 11:30 EET")
	assert.Contains(t, out, "Logged 2/2 entries")
}

func TestTimeLog_FromFileRejectsBadFlagDefaults(t *testing.T) {
	tf := testutil.NewTestFactory(t)
	rec := &timeEntryRecorder{}
	rec.register(tf)
	path := filepath.Join(t.TempDir(), "entries.json")
	require.NoError(t, os.WriteFile(path, []byte(`[{"task_id": "t1", "duration": "1h"}]`), 0o600))

	cmd := NewCmdTimeLog(tf.Factory)
	err := testutil.RunCommand(t, cmd, "--from-file", path, "--start", "25:00")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid start")
	assert.Empty(t, rec.bodies)
}
