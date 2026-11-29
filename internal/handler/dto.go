package handler

import "github.com/nahidhasan98/ajudge/internal/domain"

// JSON shapes of the API. Domain types carry no JSON tags; these do.

type listResponse[T any] struct {
	Items []T `json:"items"`
}

type problemSummaryDTO struct {
	OJ    string `json:"oj"`
	ID    string `json:"id"`
	Title string `json:"title"`
}

type searchResponse struct {
	Items       []problemSummaryDTO `json:"items"`
	Unavailable []string            `json:"unavailable"`
}

type limitsDTO struct {
	Time   string `json:"time"`
	Memory string `json:"memory"`
	Source string `json:"source"`
}

type sectionDTO struct {
	Title string `json:"title"`
	HTML  string `json:"html"`
}

type sampleDTO struct {
	Input  string `json:"input"`
	Output string `json:"output"`
}

type problemResponse struct {
	OJ            string       `json:"oj"`
	ID            string       `json:"id"`
	Title         string       `json:"title"`
	OriginURL     string       `json:"originUrl"`
	Limits        limitsDTO    `json:"limits"`
	Sections      []sectionDTO `json:"sections"`
	Samples       []sampleDTO  `json:"samples"`
	SubmitAllowed bool         `json:"submitAllowed"`
}

type languageDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func toSearchResponse(res domain.SearchResult) searchResponse {
	out := searchResponse{Items: make([]problemSummaryDTO, 0, len(res.Items)), Unavailable: nonNil(res.Unavailable)}
	for _, it := range res.Items {
		out.Items = append(out.Items, problemSummaryDTO{OJ: it.Ref.OJ, ID: it.Ref.ID, Title: it.Title})
	}
	return out
}

func toProblemResponse(p domain.Problem) problemResponse {
	out := problemResponse{
		OJ: p.Ref.OJ, ID: p.Ref.ID, Title: p.Title, OriginURL: p.OriginURL,
		Limits:        limitsDTO{Time: p.Limits.Time, Memory: p.Limits.Memory, Source: p.Limits.Source},
		Sections:      make([]sectionDTO, 0, len(p.Sections)),
		Samples:       make([]sampleDTO, 0, len(p.Samples)),
		SubmitAllowed: p.SubmitAllowed,
	}
	for _, s := range p.Sections {
		out.Sections = append(out.Sections, sectionDTO{Title: s.Title, HTML: s.HTML})
	}
	for _, s := range p.Samples {
		out.Samples = append(out.Samples, sampleDTO{Input: s.Input, Output: s.Output})
	}
	return out
}
