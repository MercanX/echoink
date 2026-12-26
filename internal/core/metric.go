package core

import (
	"encoding/json"
	"fmt"
	"strconv"
)

const (
	NotRun       = "NOT RUN" // ölçülmedi
	NotAvailable = "N/A"     // ölçüm denendi ancak araç bu değeri veremiyor
)

// Metric sayı, "NOT RUN" veya "N/A" olabilen ölçümdür. Sıfır değeri "NOT RUN"
// olduğundan doldurulması unutulan ölçüm 0 gibi görünmez.
type Metric struct {
	state string // "" ise NOT RUN
	value float64
}

const measured = "ok"

func Measured(v float64) Metric { return Metric{measured, v} }
func Unavailable() Metric       { return Metric{state: NotAvailable} }

// MeasuredOrNA sıfırı "araç veremedi" sayan ölçümler içindir.
func MeasuredOrNA(v float64) Metric {
	if v == 0 {
		return Unavailable()
	}
	return Measured(v)
}

// Value ölçülmüşse sayıyı döndürür.
func (m Metric) Value() (float64, bool) { return m.value, m.state == measured }

func (m Metric) String() string {
	switch m.state {
	case measured:
		return strconv.FormatFloat(m.value, 'f', -1, 64)
	case NotAvailable:
		return NotAvailable
	}
	return NotRun
}

func (m Metric) MarshalJSON() ([]byte, error) {
	if m.state == measured {
		return json.Marshal(m.value)
	}
	return json.Marshal(m.String())
}

func (m *Metric) UnmarshalJSON(b []byte) error {
	switch string(b) {
	case `"` + NotRun + `"`:
		*m = Metric{}
		return nil
	case `"` + NotAvailable + `"`:
		*m = Unavailable()
		return nil
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return fmt.Errorf("geçersiz ölçüm %s", b)
	}
	*m = Measured(v)
	return nil
}
