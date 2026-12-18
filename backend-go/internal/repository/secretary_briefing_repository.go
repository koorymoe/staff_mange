package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ═══ 🎧 ملخصات كمال الطويلة (ع 12-18) — التخزين ═══
// كل ملخص يخص صاحبه بس (المالك أو المدير): كل استعلام مقيّد بـownerId.

// BriefingSection قسم واحد من الملخص: عنوانه ونصه المكتوب للإلقاء.
type BriefingSection struct {
	Title string `json:"title"`
	Goal  string `json:"goal,omitempty"`
	Text  string `json:"text"`
}

// SecretaryBriefing الملخص بكل مراحله.
type SecretaryBriefing struct {
	ID        string          `db:"id" json:"id"`
	OwnerID   string          `db:"ownerId" json:"-"`
	Topic     string          `db:"topic" json:"topic"`
	Title     string          `db:"title" json:"title"`
	Minutes   int             `db:"minutes" json:"minutes"`
	Style     string          `db:"style" json:"style"`
	Status    string          `db:"status" json:"status"`
	Dossier   string          `db:"dossier" json:"-"`
	Outline   json.RawMessage `db:"outline" json:"-"`
	Sections  json.RawMessage `db:"sections" json:"-"`
	Words     int             `db:"words" json:"words"`
	Error     *string         `db:"error" json:"error"`
	CreatedAt time.Time       `db:"createdAt" json:"createdAt"`
	UpdatedAt time.Time       `db:"updatedAt" json:"updatedAt"`
}

// OutlineList الخطة (عناوين الأقسام وهدف كل واحد).
func (b *SecretaryBriefing) OutlineList() []BriefingSection {
	var out []BriefingSection
	_ = json.Unmarshal(b.Outline, &out)
	return out
}

// SectionList الأقسام الي انكتبت لحد هسه.
func (b *SecretaryBriefing) SectionList() []BriefingSection {
	var out []BriefingSection
	_ = json.Unmarshal(b.Sections, &out)
	return out
}

var ErrBriefingNotFound = errors.New("الملخص غير موجود")

const briefingCols = `id, "ownerId", topic, title, minutes, style, status, dossier, outline, sections, words, error, "createdAt", "updatedAt"`

// CreateBriefing ملخص جديد بحالة QUEUED.
func (r *SecretaryRepository) CreateBriefing(owner, topic string, minutes int, style string) (*SecretaryBriefing, error) {
	var b SecretaryBriefing
	err := r.db.Get(&b, `INSERT INTO "SecretaryBriefing" (id, "ownerId", topic, minutes, style)
		VALUES ($1, $2, $3, $4, $5) RETURNING `+briefingCols, uuid.NewString(), owner, topic, minutes, style)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// Briefing ملخص واحد لصاحبه (owner فاضي = للخدمة الداخلية بس).
func (r *SecretaryRepository) Briefing(owner, id string) (*SecretaryBriefing, error) {
	var b SecretaryBriefing
	var err error
	if owner == "" {
		err = r.db.Get(&b, `SELECT `+briefingCols+` FROM "SecretaryBriefing" WHERE id = $1`, id)
	} else {
		err = r.db.Get(&b, `SELECT `+briefingCols+` FROM "SecretaryBriefing" WHERE id = $1 AND "ownerId" = $2`, id, owner)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBriefingNotFound
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// Briefings آخر ملخصات صاحبها (بلا النصوص الثقيلة).
func (r *SecretaryRepository) Briefings(owner string, limit int) ([]SecretaryBriefing, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	out := []SecretaryBriefing{}
	err := r.db.Select(&out, `SELECT id, "ownerId", topic, title, minutes, style, status, ''::text AS dossier,
		outline, sections, words, error, "createdAt", "updatedAt"
		FROM "SecretaryBriefing" WHERE "ownerId" = $1 ORDER BY "createdAt" DESC LIMIT $2`, owner, limit)
	return out, err
}

// ActiveBriefings الي بعدها تنكتب (للرجوع بعد إعادة تشغيل السيرفر).
func (r *SecretaryRepository) ActiveBriefings() ([]string, error) {
	var ids []string
	err := r.db.Select(&ids, `SELECT id FROM "SecretaryBriefing"
		WHERE status IN ('QUEUED','RESEARCH','PLAN','WRITING') ORDER BY "createdAt"`)
	return ids, err
}

// SetBriefingStatus يغيّر المرحلة (والخطأ إذا أكو).
func (r *SecretaryRepository) SetBriefingStatus(id, status string, errMsg *string) error {
	_, err := r.db.Exec(`UPDATE "SecretaryBriefing" SET status = $2, error = $3, "updatedAt" = now() WHERE id = $1`, id, status, errMsg)
	return err
}

// SaveBriefingDossier نتيجة البحث (الحقائق من النظام).
func (r *SecretaryRepository) SaveBriefingDossier(id, dossier string) error {
	_, err := r.db.Exec(`UPDATE "SecretaryBriefing" SET dossier = $2, "updatedAt" = now() WHERE id = $1`, id, dossier)
	return err
}

// SaveBriefingOutline الخطة والعنوان.
func (r *SecretaryRepository) SaveBriefingOutline(id, title string, outline []BriefingSection) error {
	raw, err := json.Marshal(outline)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(`UPDATE "SecretaryBriefing" SET title = $2, outline = $3, "updatedAt" = now() WHERE id = $1`, id, title, raw)
	return err
}

// SaveBriefingSections الأقسام المكتوبة لحد هسه وعدد كلماتها.
func (r *SecretaryRepository) SaveBriefingSections(id string, sections []BriefingSection, words int) error {
	raw, err := json.Marshal(sections)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(`UPDATE "SecretaryBriefing" SET sections = $2, words = $3, "updatedAt" = now() WHERE id = $1`, id, raw, words)
	return err
}

// DeleteBriefing يحذف ملخص صاحبه.
func (r *SecretaryRepository) DeleteBriefing(owner, id string) error {
	res, err := r.db.Exec(`DELETE FROM "SecretaryBriefing" WHERE id = $1 AND "ownerId" = $2`, id, owner)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrBriefingNotFound
	}
	return nil
}
