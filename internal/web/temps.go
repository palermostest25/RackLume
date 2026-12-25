// SPDX-License-Identifier: MIT

package web

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/engine"
	"github.com/palermostest25/RackLume/internal/store"
)

func (s *Server) handleTemps(w http.ResponseWriter, r *http.Request) {
	st := s.st.Get()
	th := st.Settings.Thermal
	q := r.URL.Query()

	hours := th.DefaultWindowHours
	if hs := q.Get("hours"); hs != "" {
		if n, err := strconv.Atoi(hs); err == nil && n > 0 {
			hours = n
		}
	}
	mode := th.DefaultMode
	if m := q.Get("mode"); m == "simple" || m == "detail" {
		mode = m
	}
	maxPoints := 360
	if mp := q.Get("maxPoints"); mp != "" {
		if n, err := strconv.Atoi(mp); err == nil && n >= 0 {
			maxPoints = n
		}
	}
	if maxPoints > 4000 {
		maxPoints = 4000
	}
	includeHidden := th.IncludeHidden
	if ih := q.Get("includeHidden"); ih == "1" || ih == "true" {
		includeHidden = true
	} else if ih == "0" || ih == "false" {
		includeHidden = false
	}
	includeDrives := th.IncludeDrivesOn()
	if idr := q.Get("includeDrives"); idr == "1" || idr == "true" {
		includeDrives = true
	} else if idr == "0" || idr == "false" {
		includeDrives = false
	}
	var roles []string
	if rs := strings.TrimSpace(q.Get("roles")); rs != "" {
		for _, part := range strings.Split(rs, ",") {
			if p := strings.TrimSpace(part); p != "" {
				roles = append(roles, p)
			}
		}
	}
	ignoreHidden := q.Get("all") == "1" || q.Get("all") == "true"

	res := s.eng.QueryTemps(engine.TempQuery{
		Hours:         hours,
		Mode:          mode,
		DeviceID:      q.Get("device"),
		Roles:         roles,
		IncludeHidden: includeHidden,
		IncludeDrives: includeDrives,
		MaxPoints:     maxPoints,
		PinnedSensors: th.PinnedSensors,
		HiddenSensors: th.HiddenSensors,
		IgnoreHidden:  ignoreHidden,
	})
	writeJSON(w, 200, map[string]any{
		"from":              res.From,
		"to":                res.To,
		"hours":             res.Hours,
		"retentionHours":    res.RetentionHours,
		"sampleIntervalSec": res.SampleIntervalSec,
		"mode":              res.Mode,
		"series":            res.Series,
		"allSensors":        res.AllSensors,
		"config":            th,
	})
}

func (s *Server) handleTempsExport(w http.ResponseWriter, r *http.Request) {
	st := s.st.Get()
	th := st.Settings.Thermal
	q := r.URL.Query()
	hours := th.RetentionHours
	if hs := q.Get("hours"); hs != "" {
		if n, err := strconv.Atoi(hs); err == nil && n > 0 {
			hours = n
		}
	}
	res := s.eng.QueryTemps(engine.TempQuery{
		Hours:         hours,
		Mode:          "detail",
		DeviceID:      q.Get("device"),
		IncludeHidden: true,
		IncludeDrives: true,
		MaxPoints:     0, // full resolution
		IgnoreHidden:  true,
	})
	format := strings.ToLower(q.Get("format"))
	if format == "json" {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="racklume-temps-%dh.json"`, res.Hours))
		writeJSON(w, 200, res)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="racklume-temps-%dh.csv"`, res.Hours))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"timestamp", "unix", "device", "device_id", "sensor", "sensor_id", "role", "temp_c"})
	for _, ser := range res.Series {
		for _, pt := range ser.Points {
			_ = cw.Write([]string{
				time.Unix(pt.T, 0).UTC().Format(time.RFC3339),
				strconv.FormatInt(pt.T, 10),
				ser.DeviceName,
				ser.DeviceID,
				ser.Label,
				ser.SensorID,
				ser.Role,
				fmt.Sprintf("%.1f", pt.V),
			})
		}
	}
	cw.Flush()
}

func validateThermalConfig(c *store.ThermalConfig) error {
	if c.RetentionHours < 1 || c.RetentionHours > 168 {
		return errors.New("retentionHours must be between 1 and 168 (7 days)")
	}
	if c.SampleIntervalSec < 10 || c.SampleIntervalSec > 600 {
		return errors.New("sampleIntervalSec must be between 10 and 600 seconds")
	}
	if c.DefaultWindowHours < 1 || c.DefaultWindowHours > c.RetentionHours {
		return fmt.Errorf("defaultWindowHours must be between 1 and retentionHours (%d)", c.RetentionHours)
	}
	if c.DefaultMode != "simple" && c.DefaultMode != "detail" {
		return errors.New("defaultMode must be simple or detail")
	}
	if c.GroupBy != "device" && c.GroupBy != "role" && c.GroupBy != "overlay" {
		return errors.New("groupBy must be device, role or overlay")
	}
	if c.TVRotateSec != 0 && (c.TVRotateSec < 5 || c.TVRotateSec > 600) {
		return errors.New("tvRotateSec must be 5–600 seconds")
	}
	if len(c.PinnedSensors) > 200 || len(c.HiddenSensors) > 500 || len(c.TVCycleList) > 50 {
		return errors.New("sensor or board list is too large")
	}
	return nil
}

func (s *Server) handleThermalSettings(w http.ResponseWriter, r *http.Request) {
	var in store.ThermalConfig
	if !readJSON(w, r, &in) {
		return
	}
	if err := validateThermalConfig(&in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	err := s.st.Update(func(st *store.State) error {
		st.Settings.Thermal = in
		return nil
	})
	if err == nil && s.eng != nil {
		s.eng.Kick()
	}
	respond(w, err)
}
