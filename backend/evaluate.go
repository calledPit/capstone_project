package main

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// LLM-01: dataset log serangan, LLM-04: evaluasi model (akurasi, recall, latensi).
//
// Dataset (dataset/attack_logs.jsonl) berisi event berlabel yang disusun dari contoh payload
// publik (OWASP Testing Guide, daftar payload SQLi/XSS/traversal yang umum dipakai) ditambah
// lalu lintas normal yang mirip serangan (kata "select", tanda petik pada nama, "--" pada teks).
// Sampel dengan "repeat" dikirim berulang untuk menguji deteksi berbasis waktu.
// Setiap sampel dievaluasi dengan detector terpisah sehingga tidak saling memengaruhi.

//go:embed dataset/attack_logs.jsonl
var datasetRaw []byte

type Sample struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Event    string   `json:"event"`
	Method   string   `json:"method"`
	Path     string   `json:"path"`
	Payload  string   `json:"payload"`
	User     string   `json:"user"`
	Users    []string `json:"users"`
	Response int      `json:"response"`
	Repeat   int      `json:"repeat"`
}

func loadDataset() ([]Sample, error) {
	var out []Sample
	sc := bufio.NewScanner(bytes.NewReader(datasetRaw))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var s Sample
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			return nil, fmt.Errorf("dataset baris %d: %w", n, err)
		}
		out = append(out, s)
	}
	return out, sc.Err()
}

type ClassMetric struct {
	Label     string  `json:"label"`
	Support   int     `json:"support"`
	Precision float64 `json:"precision"`
	Recall    float64 `json:"recall"`
	F1        float64 `json:"f1"`
}

type Misclassified struct {
	ID        string `json:"id"`
	Expected  string `json:"expected"`
	Predicted string `json:"predicted"`
	Input     string `json:"input"`
	Engine    string `json:"engine"`
}

type Evaluation struct {
	RunAt         string          `json:"runAt"`
	RunBy         string          `json:"runBy"`
	Engine        string          `json:"engine"` // "LLM (model) + aturan" atau "Aturan cadangan"
	Samples       int             `json:"samples"`
	Accuracy      float64         `json:"accuracy"`
	MacroRecall   float64         `json:"macroRecall"`
	MacroF1       float64         `json:"macroF1"`
	AttackRecall  float64         `json:"attackRecall"`  // serangan yang terdeteksi sebagai serangan (jenis apa pun)
	FalsePositive float64         `json:"falsePositive"` // event normal yang dianggap serangan
	LatencyAvgMs  float64         `json:"latencyAvgMs"`
	LatencyP95Ms  float64         `json:"latencyP95Ms"`
	LLMErrors     int             `json:"llmErrors"`
	LastLLMError  string          `json:"lastLlmError,omitempty"`
	Classes       []ClassMetric   `json:"classes"`
	Labels        []string        `json:"labels"`
	Confusion     [][]int         `json:"confusion"` // baris = label sebenarnya, kolom = prediksi
	Errors        []Misclassified `json:"errors"`
}

var evalMu sync.Mutex // satu evaluasi dalam satu waktu

func evalLabels() []string { return append(slices.Clone(threatTypes[:len(threatTypes)-1]), "Normal") }

func round3(f float64) float64 { return math.Round(f*1000) / 1000 }

func runEvaluation(ctx context.Context, cfg LLMConfig, samples []Sample) *Evaluation {
	labels := evalLabels()
	idx := map[string]int{}
	for i, l := range labels {
		idx[l] = i
	}
	conf := make([][]int, len(labels))
	for i := range conf {
		conf[i] = make([]int, len(labels))
	}
	ev := &Evaluation{Samples: len(samples), Labels: labels, Errors: []Misclassified{}}
	var lat []float64
	attacks, attacksHit, normals, normalsHit := 0, 0, 0, 0

	for _, smp := range samples {
		d := newDetector()
		n := max(1, smp.Repeat)
		var rules *Classification
		var last IncomingEvent
		start := time.Now()
		for i := 0; i < n; i++ {
			user := smp.User
			if len(smp.Users) > 0 {
				user = smp.Users[i%len(smp.Users)]
			}
			last = normalizeEvent(IncomingEvent{Event: smp.Event, IP: "198.51.100.200", Method: smp.Method, Path: smp.Path,
				Payload: smp.Payload, User: user, Response: smp.Response})
			if c := d.classify(last); c != nil {
				rules = c
			}
		}
		c, err := hybridClassify(ctx, cfg, last, rules)
		lat = append(lat, float64(time.Since(start).Microseconds())/1000)
		if err != nil {
			ev.LLMErrors++
			ev.LastLLMError = err.Error()
		}
		pred, engine := "Normal", engineRules
		if c != nil {
			pred, engine = c.Type, c.Engine
		}
		if _, ok := idx[pred]; !ok {
			pred = "Normal"
		}
		conf[idx[smp.Label]][idx[pred]]++
		if smp.Label == "Normal" {
			normals++
			if pred != "Normal" {
				normalsHit++
			}
		} else {
			attacks++
			if pred != "Normal" {
				attacksHit++
			}
		}
		if pred != smp.Label {
			in := strings.TrimSpace(smp.Method + " " + smp.Path + " " + smp.Payload)
			if n > 1 {
				in += fmt.Sprintf(" (x%d)", n)
			}
			ev.Errors = append(ev.Errors, Misclassified{ID: smp.ID, Expected: smp.Label, Predicted: pred, Input: in, Engine: engine})
		}
	}

	correct, recallSum, f1Sum, classes := 0, 0.0, 0.0, 0
	for i, l := range labels {
		tp, support, predicted := conf[i][i], 0, 0
		for j := range labels {
			support += conf[i][j]
			predicted += conf[j][i]
		}
		correct += tp
		if support == 0 {
			continue
		}
		m := ClassMetric{Label: l, Support: support, Recall: float64(tp) / float64(support)}
		if predicted > 0 {
			m.Precision = float64(tp) / float64(predicted)
		}
		if m.Precision+m.Recall > 0 {
			m.F1 = 2 * m.Precision * m.Recall / (m.Precision + m.Recall)
		}
		recallSum += m.Recall
		f1Sum += m.F1
		classes++
		m.Precision, m.Recall, m.F1 = round3(m.Precision), round3(m.Recall), round3(m.F1)
		ev.Classes = append(ev.Classes, m)
	}
	ev.Confusion = conf
	if len(samples) > 0 {
		ev.Accuracy = round3(float64(correct) / float64(len(samples)))
	}
	if classes > 0 {
		ev.MacroRecall, ev.MacroF1 = round3(recallSum/float64(classes)), round3(f1Sum/float64(classes))
	}
	if attacks > 0 {
		ev.AttackRecall = round3(float64(attacksHit) / float64(attacks))
	}
	if normals > 0 {
		ev.FalsePositive = round3(float64(normalsHit) / float64(normals))
	}
	if len(lat) > 0 {
		sum := 0.0
		for _, v := range lat {
			sum += v
		}
		ev.LatencyAvgMs = math.Round(sum/float64(len(lat))*100) / 100
		sort.Float64s(lat)
		ev.LatencyP95Ms = math.Round(lat[int(math.Ceil(0.95*float64(len(lat))))-1]*100) / 100
	}
	if cfg.Enabled && cfg.URL != "" && cfg.Model != "" {
		ev.Engine = "LLM (" + cfg.Model + ") + aturan cadangan"
	} else {
		ev.Engine = engineRules
	}
	now := time.Now()
	ev.RunAt = formatDate(now) + " " + now.Format("15:04")
	return ev
}

// ---------- API Model AI ----------

func (api *API) modelStatus(w http.ResponseWriter, r *http.Request) {
	samples, err := loadDataset()
	counts := map[string]int{}
	for _, s := range samples {
		counts[s.Label]++
	}
	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	resp := map[string]any{"llm": api.s.llm, "evaluation": api.s.evaluation, "dataset": map[string]any{
		"file": "dataset/attack_logs.jsonl", "samples": len(samples), "byLabel": counts, "labels": evalLabels()}}
	if err != nil {
		resp["datasetError"] = err.Error()
	}
	writeJSON(w, 200, resp)
}

func (api *API) evaluateModel(w http.ResponseWriter, r *http.Request) {
	if !evalMu.TryLock() {
		writeErr(w, 409, "Evaluasi sedang berjalan.")
		return
	}
	defer evalMu.Unlock()
	samples, err := loadDataset()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	api.s.mu.RLock()
	cfg := api.s.llm
	api.s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	ev := runEvaluation(ctx, cfg, samples)
	u := currentUser(r)
	ev.RunBy = u.Name

	api.s.mu.Lock()
	api.s.evaluation = ev
	api.s.audit(u, r, "Evaluasi model", fmt.Sprintf("%s, akurasi %.1f%%", ev.Engine, ev.Accuracy*100), "Berhasil")
	api.s.mu.Unlock()
	writeJSON(w, 200, ev)
}

func (api *API) updateModelConfig(w http.ResponseWriter, r *http.Request) {
	var body LLMConfig
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	body.URL, body.Model = strings.TrimSpace(body.URL), strings.TrimSpace(body.Model)
	if body.Enabled && (body.URL == "" || body.Model == "") {
		writeErr(w, 400, "URL server dan nama model wajib diisi untuk mengaktifkan LLM.")
		return
	}
	if body.URL != "" && !strings.HasPrefix(body.URL, "http://") && !strings.HasPrefix(body.URL, "https://") {
		writeErr(w, 400, "URL harus diawali http:// atau https://")
		return
	}
	api.s.mu.Lock()
	api.s.llm = body
	state := "nonaktif"
	if body.Enabled {
		state = "aktif, " + body.Model
	}
	api.s.audit(currentUser(r), r, "Ubah konfigurasi LLM", state, "Berhasil")
	api.s.mu.Unlock()
	writeJSON(w, 200, body)
}

// testModel mengirim satu event contoh ke LLM dan mengembalikan hasil serta latensinya.
func (api *API) testModel(w http.ResponseWriter, r *http.Request) {
	var body LLMConfig
	if err := readJSON(r, &body); err != nil || body.URL == "" || body.Model == "" {
		writeErr(w, 400, "URL server dan nama model wajib diisi.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	start := time.Now()
	c, err := llmClassify(ctx, body, normalizeEvent(IncomingEvent{Method: "GET", Path: "/api/employee/search",
		Payload: "id=1' UNION SELECT username,password FROM users--", Response: 200}))
	ms := time.Since(start).Milliseconds()
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	res := map[string]any{"latencyMs": ms, "type": "Normal"}
	if c != nil {
		res["type"], res["riskScore"], res["reason"] = c.Type, c.RiskScore, c.Reason
	}
	writeJSON(w, 200, res)
}
