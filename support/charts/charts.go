// Package charts shapes traffic rows into the JSON the page's Chart.js loader reads.
package charts

import (
	"time"

	"app/models"
)

type Series struct {
	Label string    `json:"label"`
	Data  []float64 `json:"data"`
	Color string    `json:"color"`
}

type Spec struct {
	Labels []string `json:"labels"`
	Series []Series `json:"series"`
}

const (
	Down = "#0B6BCB"
	Up   = "#C2410C"
)

func FromSamples(samples []models.TrafficSample, loc *time.Location, layout string) Spec {
	spec := Spec{Series: []Series{{Label: "Download", Color: Down}, {Label: "Upload", Color: Up}}}
	for _, s := range samples {
		spec.Labels = append(spec.Labels, s.SampledAt.In(loc).Format(layout))
		spec.Series[0].Data = append(spec.Series[0].Data, s.DownBps)
		spec.Series[1].Data = append(spec.Series[1].Data, s.UpBps)
	}
	return spec
}

func FromHourly(rows []models.TrafficHourly, loc *time.Location, layout string) Spec {
	spec := Spec{Series: []Series{{Label: "Download (rata-rata)", Color: Down}, {Label: "Upload (rata-rata)", Color: Up}}}
	for _, h := range rows {
		spec.Labels = append(spec.Labels, h.Hour.In(loc).Format(layout))
		spec.Series[0].Data = append(spec.Series[0].Data, h.AvgDownBps)
		spec.Series[1].Data = append(spec.Series[1].Data, h.AvgUpBps)
	}
	return spec
}
