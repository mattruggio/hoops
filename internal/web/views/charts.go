package views

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mattruggio/hoops/internal/stats"
)

// metric is what a chart shows.
type metric string

const (
	made    metric = "made"
	taken   metric = "taken"
	percent metric = "percent"
)

// chart draws one metric as bars with a trend line. It is drawn in a box one
// unit wide per bar and 100 tall, stretched to fit the page. The trend keeps
// its width through non-scaling-stroke, and labels are HTML around the box
// so text is never stretched.
type chart struct {
	Metric  metric
	Unit    stats.Unit
	Buckets []stats.Bucket
	Max     int // value at the top edge
}

func newChart(m metric, s stats.Summary) chart {
	c := chart{m, s.Unit, s.Buckets, 100}
	if m != percent {
		top := 0.0
		for _, b := range s.Buckets {
			top = max(top, c.value(b.Total))
		}
		c.Max = niceMax(int(top))
	}
	return c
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

func (c chart) title() string {
	switch c.Metric {
	case made:
		return "Shots made per " + string(c.Unit)
	case taken:
		return "Shots taken per " + string(c.Unit)
	}
	return "FG% per " + string(c.Unit)
}

func (c chart) value(t stats.Total) float64 {
	switch c.Metric {
	case made:
		return float64(t.Made)
	case taken:
		return float64(t.Taken)
	}
	return t.Percent()
}

func (c chart) axis(v int) string {
	if c.Metric == percent {
		return fmt.Sprintf("%d%%", v)
	}
	return commas(v)
}

func num(v float64) string { return fmt.Sprintf("%.2f", v) }

func (c chart) viewBox() string { return fmt.Sprintf("0 0 %d 100", len(c.Buckets)) }

func (c chart) y(v float64) float64 { return 100 - 100*v/float64(c.Max) }

// trend is an SVG path, broken where there is nothing to average.
func (c chart) trend() string {
	var path strings.Builder
	command := "M"
	for i, b := range c.Buckets {
		if b.TrendUnits == 0 || c.Metric == percent && b.Trend.Taken == 0 {
			command = "M"
			continue
		}
		v := c.value(b.Trend)
		if c.Metric != percent {
			v /= float64(b.TrendUnits)
		}
		fmt.Fprintf(&path, "%s%.1f %.2f", command, float64(i)+0.5, c.y(v))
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
	case b.Taken == 0:
		return c.label(b) + ": no shots"
	case c.Metric == percent:
		return fmt.Sprintf("%s: %s (%s of %s)", c.label(b), percentText(b.Total), commas(b.Made), commas(b.Taken))
	}
	return fmt.Sprintf("%s: %s %s", c.label(b), commas(int(c.value(b.Total))), c.Metric)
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
