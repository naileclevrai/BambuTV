package printer

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// num accepte les nombres que Bambu envoie tantôt en nombre, tantôt en texte.
type num struct {
	v  float64
	ok bool
}

func (n *num) UnmarshalJSON(b []byte) error {
	f, err := strconv.ParseFloat(strings.Trim(string(b), `" `), 64)
	*n = num{f, err == nil}
	return nil // une valeur illisible ne doit pas faire perdre tout le message
}

func (n num) int() int { return int(n.v) }

// str accepte un texte ou un nombre.
type str struct {
	v  string
	ok bool
}

func (s *str) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	if json.Unmarshal(b, &s.v) != nil {
		s.v = string(b)
	}
	s.ok = true
	return nil
}

// list ignore un type inattendu au lieu de rejeter tout le message.
type list[T any] struct {
	v  []T
	ok bool
}

func (l *list[T]) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '[' {
		l.ok = json.Unmarshal(b, &l.v) == nil
	}
	return nil
}

type packedTemp struct {
	Info struct {
		Temp num `json:"temp"`
	} `json:"info"`
}

type trayMsg struct {
	ID     num       `json:"id"`
	Type   str       `json:"tray_type"`
	Name   str       `json:"tray_sub_brands"`
	Color  str       `json:"tray_color"`
	Cols   list[str] `json:"cols"`
	Remain num       `json:"remain"`
}

type amsMsg struct {
	ID          num           `json:"id"`
	Info        str           `json:"info"`
	Temp        num           `json:"temp"`
	Humidity    num           `json:"humidity"`
	HumidityRaw num           `json:"humidity_raw"`
	DryTime     num           `json:"dry_time"`
	Tray        list[trayMsg] `json:"tray"`
	DrySetting  struct {
		Temp num `json:"dry_temperature"`
	} `json:"dry_setting"`
}

// report couvre les champs utiles de push_status. Tout est optionnel :
// l'imprimante envoie un état complet après pushall, puis des différences.
type report struct {
	Command    str `json:"command"`
	GcodeState str `json:"gcode_state"`
	Subtask    str `json:"subtask_name"`
	GcodeFile  str `json:"gcode_file"`
	Percent    num `json:"mc_percent"`
	Remaining  num `json:"mc_remaining_time"`
	Layer      num `json:"layer_num"`
	Layers     num `json:"total_layer_num"`
	Stage      num `json:"stg_cur"`
	SpeedLevel num `json:"spd_lvl"`
	SpeedPct   num `json:"spd_mag"`
	Nozzle     num `json:"nozzle_temper"`
	NozzleTgt  num `json:"nozzle_target_temper"`
	Bed        num `json:"bed_temper"`
	BedTgt     num `json:"bed_target_temper"`
	Chamber    num `json:"chamber_temper"`
	FanPart    num `json:"cooling_fan_speed"`
	FanAux     num `json:"big_fan1_speed"`
	FanChamber num `json:"big_fan2_speed"`
	FanHotend  num `json:"heatbreak_fan_speed"`
	PrintError num `json:"print_error"`
	HMS        list[struct {
		Attr num `json:"attr"`
		Code num `json:"code"`
	}] `json:"hms"`
	Ipcam struct {
		RTSP str `json:"rtsp_url"`
	} `json:"ipcam"`
	Ams struct {
		Units     list[amsMsg] `json:"ams"`
		TrayNow   num          `json:"tray_now"`
		TrayExist str          `json:"tray_exist_bits"`
	} `json:"ams"`
	Device struct {
		Airduct struct {
			Parts list[struct {
				ID    num `json:"id"`
				State num `json:"state"`
			}] `json:"parts"`
		} `json:"airduct"`
		Bed      packedTemp `json:"bed"`
		CTC      packedTemp `json:"ctc"`
		Extruder struct {
			Info list[struct {
				ID   num `json:"id"`
				Temp num `json:"temp"`
				Now  num `json:"snow"`
			}] `json:"info"`
		} `json:"extruder"`
	} `json:"device"`
}

type Temp struct {
	Current float64 `json:"current"`
	Target  float64 `json:"target"`
}

type Fan struct {
	Name    string `json:"name"`
	Percent int    `json:"percent"`
}

type Slot struct {
	Number int      `json:"number"`
	Empty  bool     `json:"empty"`
	Active bool     `json:"active"`
	Type   string   `json:"type"`
	Name   string   `json:"name"`
	Colors []string `json:"colors"`
	Remain *int     `json:"remain"` // absent pour une bobine sans puce RFID
}

type AMS struct {
	ID         int      `json:"id"`
	Temp       *float64 `json:"temp"`
	Humidity   *int     `json:"humidity"`
	Drying     bool     `json:"drying"`
	DryLabel   string   `json:"dryLabel"`
	DryMinutes int      `json:"dryMinutes"`
	DryTemp    int      `json:"dryTemp"`
	Slots      []Slot   `json:"slots"`
	dryStatus  int
}

type Alert struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // error, warning, info
	Text     string `json:"text"`
}

// View est l'état envoyé au navigateur. Aucun identifiant n'y figure.
type View struct {
	Link       string  `json:"link"` // connecting, online, offline, denied
	LinkText   string  `json:"linkText"`
	Ready      bool    `json:"ready"`
	Camera     string  `json:"camera"` // unknown, enabled, disabled
	State      string  `json:"state"`
	StateLabel string  `json:"stateLabel"`
	Stage      string  `json:"stage"`
	File       string  `json:"file"`
	Percent    int     `json:"percent"`
	Remaining  int     `json:"remaining"` // minutes
	ETA        int64   `json:"eta"`       // ms epoch, 0 si inconnue
	Layer      int     `json:"layer"`
	Layers     int     `json:"layers"`
	Nozzle     *Temp   `json:"nozzle"`
	Bed        *Temp   `json:"bed"`
	Chamber    *Temp   `json:"chamber"`
	Speed      string  `json:"speed"`
	SpeedPct   int     `json:"speedPercent"`
	Fans       []Fan   `json:"fans"`
	AMS        []AMS   `json:"ams"`
	External   bool    `json:"external"` // bobine externe en cours d'utilisation
	Alerts     []Alert `json:"alerts"`
}

type state struct {
	View
	subtask, gcode string
	fans           map[int]int
	airduct        bool
	exist          uint64
	hasExist       bool
	now            int // (ams << 8) | emplacement ; -1 = aucun
	hasSnow        bool
	hms            []Alert
	printErr       *Alert
	units          map[int]*AMS
}

const fanHotend = 100 // identifiant interne, hors de la numérotation airduct

func newState() *state {
	return &state{
		View:  View{Link: "connecting", LinkText: "Connexion à l'imprimante…", Camera: "unknown"},
		fans:  map[int]int{},
		units: map[int]*AMS{},
		now:   -1,
	}
}

func setInt(dst *int, n num) {
	if n.ok {
		*dst = n.int()
	}
}

func setTemp(dst **Temp, cur, tgt, packed num) {
	if !cur.ok && !tgt.ok && !packed.ok {
		return
	}
	t := Temp{}
	if *dst != nil {
		t = **dst
	}
	if cur.ok {
		t.Current = cur.v
	}
	if tgt.ok {
		t.Target = tgt.v
	}
	// Protocole récent : consigne sur les 16 bits hauts, mesure sur les 16 bas.
	if packed.ok && packed.v >= 0 {
		p := uint32(packed.v)
		t.Current, t.Target = float64(p&0xFFFF), float64(p>>16)
	}
	*dst = &t
}

func (s *state) apply(r *report, now time.Time) {
	if r.GcodeState.ok {
		s.State = r.GcodeState.v
		s.Ready = true
	}
	if r.Subtask.ok {
		s.subtask = r.Subtask.v
	}
	if r.GcodeFile.ok {
		s.gcode = r.GcodeFile.v
	}
	setInt(&s.Percent, r.Percent)
	setInt(&s.Layer, r.Layer)
	setInt(&s.Layers, r.Layers)
	setInt(&s.SpeedPct, r.SpeedPct)
	if r.SpeedLevel.ok {
		s.Speed = speedLabels[r.SpeedLevel.int()]
	}
	if r.Remaining.ok {
		// L'ETA n'est recalée que si la valeur change : sinon elle oscillerait
		// d'une minute à chaque message.
		if m := r.Remaining.int(); m != s.Remaining || s.ETA == 0 {
			s.Remaining = m
			s.ETA = now.Add(time.Duration(m) * time.Minute).UnixMilli()
		}
	}
	if r.Stage.ok {
		s.Stage = stageLabels[r.Stage.int()]
	}

	// Les valeurs compactées priment dans un même message ; un message
	// différentiel qui ne contient que l'ancien champ reste pris en compte.
	var nozzlePacked num
	for _, e := range r.Device.Extruder.Info.v {
		if e.ID.int() != 0 {
			continue
		}
		nozzlePacked = e.Temp
		if e.Now.ok {
			s.now, s.hasSnow = e.Now.int(), true
		}
	}
	setTemp(&s.Nozzle, r.Nozzle, r.NozzleTgt, nozzlePacked)
	setTemp(&s.Bed, r.Bed, r.BedTgt, r.Device.Bed.Info.Temp)
	setTemp(&s.Chamber, r.Chamber, num{}, r.Device.CTC.Info.Temp)

	s.applyFans(r)
	s.applyAMS(r)

	if r.Ipcam.RTSP.ok {
		s.Camera = "enabled"
		if v := r.Ipcam.RTSP.v; v == "disable" || v == "" {
			s.Camera = "disabled"
		}
	}
	if r.HMS.ok {
		s.hms = nil
		for _, h := range r.HMS.v {
			if h.Attr.ok && h.Code.ok {
				s.hms = append(s.hms, hmsAlert(uint32(h.Attr.v), uint32(h.Code.v)))
			}
		}
	}
	if r.PrintError.ok {
		s.printErr = printErrorAlert(uint32(int64(r.PrintError.v)))
	}
}

func (s *state) applyFans(r *report) {
	parts := r.Device.Airduct.Parts
	if parts.ok {
		s.airduct = true
		got := map[int]int{}
		for _, p := range parts.v {
			if p.ID.ok && p.State.ok {
				got[(p.ID.int()>>4)&0xFF] = min(p.State.int()&0xFF, 100)
			}
		}
		// Une liste contenant 1 et 2 est un inventaire complet : les kits
		// optionnels qui n'y figurent pas ne sont pas montés.
		_, a := got[1]
		_, b := got[2]
		if a && b {
			delete(s.fans, 3)
			delete(s.fans, 10)
		}
		for id, v := range got {
			s.fans[id] = v
		}
	}
	flat := func(id int, n num) {
		if n.ok {
			s.fans[id] = min(int(n.v*100/15+0.5), 100) // échelle 0-15
		}
	}
	flat(fanHotend, r.FanHotend)
	if !s.airduct {
		flat(1, r.FanPart)
		flat(2, r.FanAux)
		flat(3, r.FanChamber)
	}
}

func (s *state) applyAMS(r *report) {
	if r.Ams.TrayExist.ok {
		if v, err := strconv.ParseUint(r.Ams.TrayExist.v, 16, 64); err == nil {
			s.exist, s.hasExist = v, true
		}
	}
	if r.Ams.TrayNow.ok && !s.hasSnow {
		switch t := r.Ams.TrayNow.int(); {
		case t == 254:
			s.now = 254 << 8
		case t == 255:
			s.now = -1
		case t >= 128:
			s.now = t << 8
		default:
			s.now = (t>>2)<<8 | t&3
		}
	}
	for _, m := range r.Ams.Units.v {
		if !m.ID.ok {
			continue
		}
		id := m.ID.int()
		u := s.units[id]
		if u == nil {
			u = &AMS{ID: id}
			s.units[id] = u
		}
		if m.Temp.ok {
			v := m.Temp.v
			u.Temp = &v
		}
		if m.HumidityRaw.ok && m.HumidityRaw.v > 0 {
			v := m.HumidityRaw.int()
			u.Humidity = &v
		}
		setInt(&u.DryMinutes, m.DryTime)
		setInt(&u.DryTemp, m.DrySetting.Temp)
		if m.Info.ok {
			if v, err := strconv.ParseUint(m.Info.v, 16, 64); err == nil {
				u.dryStatus = int(v>>4) & 0xF
			}
		}
		for _, t := range m.Tray.v {
			if !t.ID.ok || t.ID.int() < 0 || t.ID.int() > 3 {
				continue
			}
			for len(u.Slots) <= t.ID.int() {
				u.Slots = append(u.Slots, Slot{Number: len(u.Slots) + 1})
			}
			sl := &u.Slots[t.ID.int()]
			if t.Type.ok {
				sl.Type = t.Type.v
			}
			if t.Name.ok {
				sl.Name = t.Name.v
			}
			if t.Color.ok || t.Cols.ok {
				sl.Colors = colors(t)
			}
			if t.Remain.ok {
				sl.Remain = nil
				if v := t.Remain.int(); v >= 0 {
					sl.Remain = &v
				}
			}
		}
	}
}

func colors(t trayMsg) []string {
	out := []string{}
	for _, c := range t.Cols.v {
		if h := hexColor(c.v); h != "" {
			out = append(out, h)
		}
	}
	if len(out) == 0 {
		if h := hexColor(t.Color.v); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// hexColor valide RRVVBBAA et renvoie #RRVVBBAA.
func hexColor(v string) string {
	if len(v) != 8 {
		return ""
	}
	if _, err := strconv.ParseUint(v, 16, 32); err != nil {
		return ""
	}
	return "#" + v
}

func errorText(code string) string {
	if t := errorTexts()[code]; t != "" {
		return t
	}
	return "Erreur signalée par l'imprimante"
}

func hmsAlert(attr, code uint32) Alert {
	sev := "info"
	switch code >> 16 {
	case 1, 2:
		sev = "error"
	case 3:
		sev = "warning"
	}
	k := fmt.Sprintf("%08X%08X", attr, code)
	return Alert{Code: k[:4] + "-" + k[4:8] + "-" + k[8:12] + "-" + k[12:], Severity: sev, Text: errorText(k)}
}

func printErrorAlert(code uint32) *Alert {
	switch code {
	case 0, 0x0300400C, 0x0500400E: // aucune erreur, ou annulation volontaire
		return nil
	}
	k := fmt.Sprintf("%08X", code)
	return &Alert{Code: k[:4] + "-" + k[4:], Severity: "error", Text: errorText(k)}
}

var dryLabels = map[int]string{1: "Vérification", 2: "Séchage", 3: "Refroidissement", 4: "Arrêt du séchage", 5: "Erreur de séchage"}

// view construit une copie indépendante, prête à être sérialisée.
func (s *state) view() View {
	v := s.View
	v.StateLabel = stateLabels[s.State]
	if v.StateLabel == "" {
		v.StateLabel = s.State
	}
	v.File = s.subtask
	if v.File == "" && s.gcode != "" {
		v.File = strings.TrimSuffix(strings.TrimSuffix(path.Base(s.gcode), ".gcode"), ".gcode.3mf")
	}
	active := s.State == "RUNNING" || s.State == "PAUSE" || s.State == "PREPARE" || s.State == "SLICING"
	if !active {
		v.Stage = ""
		v.Remaining = 0
	}
	if !active || v.Remaining <= 0 || s.State == "PAUSE" {
		v.ETA = 0
	}

	v.Fans = []Fan{}
	for _, f := range []struct {
		id   int
		name string
	}{{1, "Pièce"}, {2, "Auxiliaire"}, {10, "Aux. gauche"}, {3, "Extraction"}, {fanHotend, "Hotend"}} {
		if p, ok := s.fans[f.id]; ok {
			v.Fans = append(v.Fans, Fan{f.name, p})
		}
	}

	nowAMS, nowSlot := s.now>>8, s.now&0xFF
	v.External = s.now >= 0 && (nowAMS == 254 || nowAMS == 255) && nowSlot != 255
	v.AMS = []AMS{}
	for id, u := range s.units {
		c := *u
		c.Slots = append([]Slot{}, u.Slots...)
		for i := range c.Slots {
			sl := &c.Slots[i]
			if s.hasExist && id < 4 {
				sl.Empty = s.exist>>(id*4+i)&1 == 0
			} else {
				sl.Empty = sl.Type == ""
			}
			sl.Active = !sl.Empty && s.now >= 0 && id == nowAMS && i == nowSlot
		}
		c.DryLabel = dryLabels[u.dryStatus]
		c.Drying = u.DryMinutes > 0 || (u.dryStatus >= 1 && u.dryStatus <= 5)
		if c.Drying && c.DryLabel == "" {
			c.DryLabel = "Séchage"
		}
		v.AMS = append(v.AMS, c)
	}
	sort.Slice(v.AMS, func(i, j int) bool { return v.AMS[i].ID < v.AMS[j].ID })

	v.Alerts = []Alert{}
	if s.printErr != nil {
		v.Alerts = append(v.Alerts, *s.printErr)
	}
	v.Alerts = append(v.Alerts, s.hms...)
	rank := map[string]int{"error": 0, "warning": 1, "info": 2}
	sort.SliceStable(v.Alerts, func(i, j int) bool { return rank[v.Alerts[i].Severity] < rank[v.Alerts[j].Severity] })
	return v
}
