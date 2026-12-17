package relay

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Raw logs and report files stay on the Runner. Compare the full set before
// selecting a bounded sample for project history.
type TestCase struct {
	Name, Status, Change string
	DurationMS           int64
}
type TestSummary struct {
	Passed, Failed, Skipped, Added, Removed, NewFailures, ExistingFailures, Fixed, Lost int
	Cases                                                                               []TestCase
}
type testReport struct {
	format string
	tests  map[string]TestCase
	broken bool
}

var badReport = errors.New("Missing, ambiguous or incomplete verification report.")

func (r *testReport) add(name, status string, ms float64) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 4096 || len(r.tests) >= 100000 || ms < 0 || ms > 1e12 || math.IsNaN(ms) || math.IsInf(ms, 0) {
		r.broken = true
		return
	}
	switch status {
	case "passed", "pass", "expected":
		status = "passed"
	case "failed", "fail", "timedOut", "unexpected", "interrupted":
		status = "failed"
	case "pending", "disabled", "todo", "skipped", "skip":
		status = "skipped"
	default:
		r.broken = true
		return
	}
	if _, ok := r.tests[name]; ok {
		r.broken = true
		return
	}
	r.tests[name] = TestCase{Name: name, Status: status, DurationMS: int64(ms)}
}

type junitSuite struct {
	Name   string       `xml:"name,attr"`
	Suites []junitSuite `xml:"testsuite"`
	Cases  []struct {
		Name    string    `xml:"name,attr"`
		Class   string    `xml:"classname,attr"`
		Seconds float64   `xml:"time,attr"`
		Failure *struct{} `xml:"failure"`
		Error   *struct{} `xml:"error"`
		Skip    *struct{} `xml:"skipped"`
	} `xml:"testcase"`
}
type playwrightSuite struct {
	Title, File string
	Suites      []playwrightSuite
	Specs       []struct {
		Title string
		Tests []struct {
			ProjectName, Status string
			Results             []struct {
				Status   string
				Duration float64
			}
		}
	}
}

func parseTests(raw []byte) (testReport, error) {
	r := testReport{tests: map[string]TestCase{}}
	raw = bytes.TrimSpace(raw)
	if bytes.HasPrefix(raw, []byte("<")) {
		var root struct {
			XMLName xml.Name
			junitSuite
		}
		if xml.Unmarshal(raw, &root) != nil || root.XMLName.Local != "testsuites" && root.XMLName.Local != "testsuite" {
			return r, badReport
		}
		r.format = "JUnit"
		queue := []junitSuite{root.junitSuite}
		for len(queue) > 0 {
			s := queue[0]
			queue = append(queue[1:], s.Suites...)
			for _, c := range s.Cases {
				if strings.TrimSpace(c.Name) == "" {
					return r, badReport
				}
				status := "passed"
				if c.Failure != nil || c.Error != nil {
					status = "failed"
				} else if c.Skip != nil {
					status = "skipped"
				}
				r.add(s.Name+" / "+c.Class+" / "+c.Name, status, c.Seconds*1000)
			}
		}
	} else {
		var data struct {
			TestResults []struct {
				Name             string
				AssertionResults []struct {
					FullName, Title, Status string
					Duration                float64
				}
			}
			Suites []playwrightSuite
		}
		validJSON := json.Unmarshal(raw, &data) == nil
		if validJSON && data.TestResults != nil {
			r.format = "Jest/Vitest"
			for _, s := range data.TestResults {
				for _, c := range s.AssertionResults {
					name := c.FullName
					if name == "" {
						name = c.Title
					}
					if strings.TrimSpace(name) == "" {
						return r, badReport
					}
					r.add(s.Name+" / "+name, c.Status, c.Duration)
				}
			}
		} else if validJSON && data.Suites != nil {
			r.format = "Playwright"
			queue := data.Suites
			for len(queue) > 0 {
				s := queue[0]
				queue = queue[1:]
				for _, sub := range s.Suites {
					sub.Title = s.Title + " / " + sub.Title
					queue = append(queue, sub)
				}
				for _, spec := range s.Specs {
					for _, c := range spec.Tests {
						if len(c.Results) == 0 {
							return r, badReport
						}
						last := c.Results[len(c.Results)-1]
						r.add(s.Title+" / "+spec.Title+" / "+c.ProjectName, last.Status, last.Duration)
					}
				}
			}
		} else {
			r.format = "Go JSON"
			dec := json.NewDecoder(bytes.NewReader(raw))
			for {
				var ev struct {
					Action, Package, Test string
					Elapsed               float64
				}
				e := dec.Decode(&ev)
				if e == io.EOF {
					break
				}
				if e != nil || ev.Action == "" || ev.Package == "" {
					return r, badReport
				}
				if ev.Test != "" && slices.Contains([]string{"pass", "fail", "skip"}, ev.Action) {
					r.add(ev.Package+" / "+ev.Test, ev.Action, ev.Elapsed*1000)
				}
			}
		}
	}
	if r.broken || len(r.tests) == 0 {
		return r, badReport
	}
	return r, nil
}

func summarizeTests(now, base testReport) TestSummary {
	var out TestSummary
	var rows []TestCase
	for name, c := range now.tests {
		b, exists := base.tests[name]
		if base.format != "" && !exists {
			out.Added++
			c.Change = "added"
		}
		switch c.Status {
		case "passed":
			out.Passed++
			if b.Status == "failed" {
				out.Fixed++
				c.Change = "fixed"
			}
		case "skipped":
			out.Skipped++
			if exists && b.Status != "skipped" {
				out.Lost++
			}
		case "failed":
			out.Failed++
			if b.Status == "failed" {
				out.ExistingFailures++
				c.Change = "existing failure"
			} else if base.format != "" {
				out.NewFailures++
				c.Change = "new failure"
			}
		}
		rows = append(rows, c)
	}
	for name, c := range base.tests {
		if _, ok := now.tests[name]; !ok {
			out.Removed++
			c.Change = "removed"
			rows = append(rows, c)
		}
	}
	slices.SortFunc(rows, func(a, b TestCase) int {
		if (a.Status == "failed") != (b.Status == "failed") {
			if a.Status == "failed" {
				return -1
			}
			return 1
		}
		if (a.Change == "") != (b.Change == "") {
			if a.Change != "" {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	for _, c := range rows[:min(24, len(rows))] {
		if strings.Contains(c.Name, "/") && strings.HasPrefix(c.Name, "/") {
			_, c.Name, _ = strings.Cut(c.Name, " / ")
		}
		c.Name = strings.Join(strings.Fields(c.Name), " ")
		if len(c.Name) > 180 {
			c.Name = string([]rune(c.Name)[:min(160, len([]rune(c.Name)))])
		}
		out.Cases = append(out.Cases, c)
	}
	return out
}

func parseCoverage(raw []byte) (*float64, error) {
	data := strings.TrimSpace(string(raw))
	var rate float64
	if strings.HasPrefix(data, "<") {
		var root struct {
			XMLName xml.Name
			Rate    *float64 `xml:"line-rate,attr"`
		}
		if xml.Unmarshal(raw, &root) != nil || root.XMLName.Local != "coverage" || root.Rate == nil {
			return nil, badReport
		}
		rate = *root.Rate
	} else {
		var hit, found int64
		for _, record := range strings.Split(data, "end_of_record") {
			if strings.TrimSpace(record) == "" {
				continue
			}
			var lf, lh int64 = -1, -1
			var lines, hits int64
			for line := range strings.Lines(record) {
				key, value, _ := strings.Cut(strings.TrimSpace(line), ":")
				if key != "LF" && key != "LH" && key != "DA" {
					continue
				}
				if key == "DA" {
					_, value, _ = strings.Cut(value, ",")
					value, _, _ = strings.Cut(value, ",")
				}
				n, e := strconv.ParseInt(value, 10, 32)
				if e != nil || n < 0 {
					return nil, badReport
				}
				switch key {
				case "LF":
					lf = n
				case "LH":
					lh = n
				case "DA":
					lines++
					if n > 0 {
						hits++
					}
				}
			}
			if lf < 0 && lh < 0 {
				lf, lh = lines, hits
			}
			if lf < 0 || lh < 0 || lh > lf || lines > 0 && (lf != lines || lh != hits) {
				return nil, badReport
			}
			hit += lh
			found += lf
		}
		if found == 0 {
			return nil, badReport
		}
		rate = float64(hit) / float64(found)
	}
	if rate < 0 || rate > 1 || math.IsNaN(rate) {
		return nil, badReport
	}
	percent := rate * 100
	return &percent, nil
}
