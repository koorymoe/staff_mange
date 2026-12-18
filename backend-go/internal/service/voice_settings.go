package service

import (
	"database/sql"
	"errors"
	"strings"
	"sync"

	"github.com/jmoiron/sqlx"
)

// ═══ 🎚️ أذن وصوت كمال وماتركس بيد المالك (ع 12-18) ═══
// «رقيلي السمع والصوت»: الأذن الأساسية والصوت ينختارن من شاشة «الصوت» بكمال وينطبقن فوراً
// (بلا إعادة تشغيل ولا تعديل إعدادات الخادم). الصف بجدول AiVoiceSetting (key = 'main'):
//   - ear فاضي = تلقائي: Scribe من ElevenLabs إذا مربوط (الأدق بالعربي المحكي)، وإلا اختيار الخادم.
//   - voiceId فاضي = الصوت المضبوط على الخادم.

// VoiceSettings اختيارات المالك بالذاكرة (تنقرا من القاعدة بالتشغيل). nil = بلا اختيارات.
type VoiceSettings struct {
	db       *sqlx.DB
	envVoice string

	mu        sync.RWMutex
	ear       string
	voiceID   string
	voiceName string
}

// NewVoiceSettings envVoice صوت الخادم الافتراضي (ELEVENLABS_VOICE_ID).
func NewVoiceSettings(db *sqlx.DB, envVoice string) *VoiceSettings {
	return &VoiceSettings{db: db, envVoice: strings.TrimSpace(envVoice)}
}

// Load يقرا الاختيار المحفوظ.
func (v *VoiceSettings) Load() error {
	if v == nil || v.db == nil {
		return nil
	}
	var row struct {
		Ear       string `db:"ear"`
		VoiceID   string `db:"voiceId"`
		VoiceName string `db:"voiceName"`
	}
	err := v.db.Get(&row, `SELECT ear, "voiceId", "voiceName" FROM "AiVoiceSetting" WHERE key = 'main'`)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	v.mu.Lock()
	v.ear, v.voiceID, v.voiceName = row.Ear, row.VoiceID, row.VoiceName
	v.mu.Unlock()
	return nil
}

// Ear الأذن الي اختارها المالك ("" = تلقائي).
func (v *VoiceSettings) Ear() string {
	if v == nil {
		return ""
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.ear
}

// VoiceID الصوت الفعلي: اختيار المالك، وإلا صوت الخادم.
func (v *VoiceSettings) VoiceID() string {
	if v == nil {
		return ""
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.voiceID != "" {
		return v.voiceID
	}
	return v.envVoice
}

// Chosen الصوت الي اختاره المالك من المكتبة (فاضي = صوت الخادم) واسمه.
func (v *VoiceSettings) Chosen() (id, name string) {
	if v == nil {
		return "", ""
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.voiceID, v.voiceName
}

// EnvVoice أكو صوت مضبوط على الخادم؟
func (v *VoiceSettings) EnvVoice() bool { return v != nil && v.envVoice != "" }

func (v *VoiceSettings) save(by string) error {
	if v.db == nil {
		return nil
	}
	var byID any
	if by != "" {
		byID = by
	}
	_, err := v.db.Exec(`INSERT INTO "AiVoiceSetting" (key, ear, "voiceId", "voiceName", "updatedById")
		VALUES ('main', $1, $2, $3, $4)
		ON CONFLICT (key) DO UPDATE SET ear = EXCLUDED.ear, "voiceId" = EXCLUDED."voiceId",
			"voiceName" = EXCLUDED."voiceName", "updatedById" = EXCLUDED."updatedById", "updatedAt" = now()`,
		v.ear, v.voiceID, v.voiceName, byID)
	return err
}

// SetEar يحفظ الأذن ("" = تلقائي).
func (v *VoiceSettings) SetEar(ear, by string) error {
	if v == nil {
		return errors.New("الإعداد غير متاح")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	old := v.ear
	v.ear = strings.TrimSpace(ear)
	if err := v.save(by); err != nil {
		v.ear = old
		return err
	}
	return nil
}

// SetVoice يحفظ الصوت (id فاضي = يرجع لصوت الخادم).
func (v *VoiceSettings) SetVoice(id, name, by string) error {
	if v == nil {
		return errors.New("الإعداد غير متاح")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	oldID, oldName := v.voiceID, v.voiceName
	v.voiceID, v.voiceName = strings.TrimSpace(id), strings.TrimSpace(name)
	if v.voiceID == "" {
		v.voiceName = ""
	}
	if err := v.save(by); err != nil {
		v.voiceID, v.voiceName = oldID, oldName
		return err
	}
	return nil
}

// ── الأذن: كل المزوّدات المربوطة، والأساسي أول ──

// Ears سلسلة الأذن لكمال وماتركس. الأساسي: اختيار المالك إذا مربوط، وإلا ElevenLabs
// (Scribe) إذا مربوط، وإلا اختيار الخادم (AI_IRIS_VOICE).
type Ears struct {
	all      []NamedSTT
	server   string
	settings *VoiceSettings
}

func NewEars(all []NamedSTT, server string, s *VoiceSettings) *Ears {
	return &Ears{all: all, server: server, settings: s}
}

func (e *Ears) has(name string) bool {
	for _, p := range e.all {
		if p.Name == name {
			return true
		}
	}
	return false
}

// Primary اسم الأذن الأساسية الآن ("" = ماكو مزوّد).
func (e *Ears) Primary() string {
	if e == nil || len(e.all) == 0 {
		return ""
	}
	if c := e.settings.Ear(); c != "" && e.has(c) {
		return c
	}
	if e.has("elevenlabs") {
		return "elevenlabs"
	}
	if e.has(e.server) {
		return e.server
	}
	return e.all[0].Name
}

// Chain المزوّدات بالأساسي أول، والباقي احتياط بنفس الترتيب.
func (e *Ears) Chain() []NamedSTT {
	if e == nil {
		return nil
	}
	p := e.Primary()
	out := make([]NamedSTT, 0, len(e.all))
	for _, x := range e.all {
		if x.Name == p {
			out = append(out, x)
		}
	}
	for _, x := range e.all {
		if x.Name != p {
			out = append(out, x)
		}
	}
	return out
}

// All كل المزوّدات (لزر «قارن»).
func (e *Ears) All() []NamedSTT {
	if e == nil {
		return nil
	}
	return e.all
}

// Has المزوّد مربوط؟
func (e *Ears) Has(name string) bool { return e != nil && e.has(name) }
