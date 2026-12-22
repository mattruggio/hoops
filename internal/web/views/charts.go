package views

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mattruggio/hoops/internal/stats"
)

// chart draws shots made or shots taken as bars with a trend line. It is
// drawn in a box one unit wide per bucket and 100 tall, stretched to fit the
// page. The trend keeps its width through non-scaling-stroke, and labels are
// HTML around the box so text is never stretched.
type chart struct {
	Name    string // "made" or "taken"
	Buckets []stats.Bucket
	Unit    stats.Unit
	Max     int // value at the top edge
}

func newChart(name string, s stats.Series, unit stats.Unit) chart {
	top := 0
	for _, b := range s.Buckets {
		top = max(top, b.N)
	}
	return chart{name, s.Buckets, unit, niceMax(top)}
}

// niceMax rounds up to an even 1, 2, 4, 6, or 8 times a power of ten, so
// that half of it is a round number too.
func niceMax(v int) int {
	unit := max(10, int(math.Pow10(len(fmt.Sprint(v))-1)))
	for _, m := range []int{1, 2, 4, 6, 8} {
		if v <= m*unit {
			return m * unit
		}
	}
	return 10 * unit
}

func num(v float64) string { return fmt.Sprintf("%.2f", v) }

func (c chart) viewBox() string { return fmt.Sprintf("0 0 %d 100", len(c.Buckets)) }

func (c chart) y(v float64) float64 { return 100 - 100*v/float64(c.Max) }

// trend is an SVG path, broken where there is nothing to average.
func (c chart) trend() string {
	var path strings.Builder
	command := "M"
	for i, b := range c.Buckets {
		if !b.HasTrend {
			command = "M"
			continue
		}
		fmt.Fprintf(&path, "%s%.1f %.2f", command, float64(i)+0.5, c.y(b.Trend))
		command = "L"
	}
	return path.String()
}

func (c chart) trendName() string {
	return fmt.Sprintf("%d-%s average", c.Unit.Window(), c.Unit)
}

func (c chart) label(b stats.Bucket) string {
	switch c.Unit {
	case stats.ByWeek:
		return "Week of " + b.Day.Format("Jan 2, 2006")
	case stats.ByMonth:
		return b.Day.Format("January 2006")
	}
	return b.Day.Format("Mon, Jan 2")
}

func (c chart) detail(b stats.Bucket) string {
	switch {
	case b.Logged:
		return fmt.Sprintf("%s: %s %s", c.label(b), commas(b.N), c.Name)
	case b.Active:
		return c.label(b) + ": not logged"
	}
	return c.label(b) + ": no shots"
}

// ticks are the dates under the chart: its start, middle, and end.
func (c chart) ticks() []string {
	n := len(c.Buckets)
	format := func(t time.Time) string {
		if c.Unit == stats.ByMonth {
			return t.Format("Jan 2006")
		}
		return t.Format("Jan 2")
	}
	return []string{format(c.Buckets[0].Day), format(c.Buckets[n/2].Day), format(c.Buckets[n-1].Day)}
}
