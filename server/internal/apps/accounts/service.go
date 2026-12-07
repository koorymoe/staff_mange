package accounts

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// Service الطريق الوحيد للكتابة على الحسابات والجلسات.
type Service struct {
	DB       *sql.DB
	Now      func() time.Time
	tries    loginGuard // قفل المحاولات الغلط لكل (اسم + عنوان)
	loginKey []byte     // مفتاح بصمة الاسم المجهول بالسجل (SetLoginKey)
}

func New(db *sql.DB) *Service {
	// بلا سر السيرفر: مفتاح عشوائي لهذا التشغيل — الاسم ما ينحفظ واضح أبداً
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		panic(err)
	}
	return &Service{DB: db, Now: time.Now, loginKey: k}
}

// SetLoginKey يشتق مفتاح البصمة من سر السيرفر — نفس الاسم = نفس البصمة بين التشغيلات.
func (s *Service) SetLoginKey(secret string) {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("accounts.login/unknown-username"))
	s.loginKey = m.Sum(nil)
}

// usernameTag بصمة قصيرة (HMAC بمفتاح السيرفر) للاسم المجرّب: تربط التكرار بلا ما تكشف النص.
// مراجعة الهجوم C25، C36 (الجولة ٤): چان الاسم ينحفظ واضح — واللي يكتب كلمة السر بخانة الاسم تنكشف بالسجل.
func (s *Service) usernameTag(username string) string {
	m := hmac.New(sha256.New, s.loginKey)
	m.Write([]byte(username))
	return "h:" + hex.EncodeToString(m.Sum(nil))[:16]
}

const (
	maxFailed     = 5
	lockFor       = 15 * time.Minute
	staffSession  = 12 * time.Hour
	clientSession = 30 * 24 * time.Hour
	bcryptCost    = 12
)

// أخطاء موجهة للمستخدم (عربي). أي خطأ ثاني = خطأ داخلي ما يطلع نصه.
type UserError = httpx.UserError

var (
	ErrBadLogin  = UserError{Msg: "اسم المستخدم أو كلمة السر غلط"}
	ErrLocked    = UserError{Msg: "محاولات غلط كثيرة من هذا الجهاز — حاول بعد ربع ساعة"}
	ErrNotFound  = UserError{Msg: "الحساب مو موجود"}
	usernameRe   = regexp.MustCompile(`^[a-z0-9_.]{3,40}$`)
	phoneRe      = regexp.MustCompile(`^07[0-9]{9}$`)
	dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), bcryptCost)
)

func normUsername(u string) string { return strings.ToLower(strings.TrimSpace(u)) }

// NormPhone أي صيغة عراقية (‎+964، مسافات، أرقام عربية) ← 07xxxxxxxxx. غلط = "".
func NormPhone(p string) string {
	var b strings.Builder
	for _, r := range p {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		}
	}
	d := b.String()
	switch {
	case strings.HasPrefix(d, "00964"):
		d = "0" + d[5:]
	case strings.HasPrefix(d, "964"):
		d = "0" + d[3:]
	case len(d) == 10 && strings.HasPrefix(d, "7"):
		d = "0" + d
	}
	if !phoneRe.MatchString(d) {
		return ""
	}
	return d
}

func checkPassword(pw, username string) error {
	if utf8.RuneCountInString(pw) < 10 {
		return UserError{Msg: "كلمة السر لازم 10 أحرف أو أكثر"}
	}
	if len(pw) > 72 {
		return UserError{Msg: "كلمة السر طويلة هواية (أقصى 72 حرف)"}
	}
	if strings.Contains(strings.ToLower(pw), username) {
		return UserError{Msg: "كلمة السر ما لازم تحتوي اسم المستخدم"}
	}
	return nil
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ─── الدخول ───

type LoginResult struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	Account   Account   `json:"account"`
}

// Login يدخل موظف أو زبون. الرسالة نفسها للحساب الغلط ولكلمة السر الغلط
// (حتى ما ينعرف شنو الحسابات الموجودة)، وbcrypt يشتغل بالحالتين (نفس الوقت).
// مراجعة الهجوم (C11، C25، C36): القفل لكل (اسم المستخدم + العنوان) — مو للحساب كله:
// الغريب ما يگدر يقفل حساب غيره (ولا المالك) عن أجهزته، والاسم اللي مو موجود ينقفل بنفس الطريقة
// (القفل ما يكشف شنو الحسابات الموجودة).
func (s *Service) Login(ctx context.Context, username, password, ip, ua string) (*LoginResult, error) {
	username = normUsername(username)
	now := s.Now()
	key := username + "|" + ip
	tag := s.usernameTag(username) // يتحسب بالمسارين (نفس الشغل)
	allowed, lockedNow := s.tries.begin(key, now)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var id, kind string
	var hash sql.NullString
	var active bool
	err = tx.QueryRowContext(ctx, `SELECT id, kind, password_hash, active
		FROM accounts WHERE username = $1 AND kind IN ('staff','customer') FOR UPDATE`, username).
		Scan(&id, &kind, &hash, &active)
	if errors.Is(err, sql.ErrNoRows) {
		// مراجعة الهجوم (C25، C36 — الجولة الثانية): نفس شغل الحساب الموجود — سطر بالسجل ويا الالتزام،
		// حتى وقت الرد وقت القفل ما يكشف الحسابات (چان الموجود أبطأ بملي ثانية لأنه يكتب بالسجل)
		reason := "locked"
		if allowed {
			bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
			reason = "unknown_user"
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorKind: string(core.Anonymous), Action: ActLogin, Outcome: "denied", Reason: reason, IP: ip,
			Changes: map[string]string{"usernameTag": tag}}); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		if !allowed || lockedNow {
			return nil, ErrLocked
		}
		return nil, ErrBadLogin
	}
	if err != nil {
		return nil, err
	}
	if !allowed {
		// مراجعة 12-04 (ثانية): المحاولة وقت القفل تنسجل هم (تخمين متواصل يبين بالسجل)
		if err := audit.Record(ctx, tx, audit.Entry{ActorKind: kind, ActorID: id, Action: ActLogin, TargetType: "account", TargetID: id, Outcome: "denied", Reason: "locked", IP: ip}); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, ErrLocked
	}
	// مراجعة 12-04 (ثانية): bcrypt يمشي دايماً (حتى للموقوف/بلا رمز) — وقت الرد ما يكشف الحسابات الموقوفة
	ph := dummyHash
	if hash.Valid {
		ph = []byte(hash.String)
	}
	pwOK := bcrypt.CompareHashAndPassword(ph, []byte(password)) == nil
	if !active || !hash.Valid || !pwOK {
		if _, err := tx.ExecContext(ctx, `UPDATE accounts SET failed_logins = failed_logins + 1 WHERE id = $1`, id); err != nil {
			return nil, err
		}
		reason := "bad_password"
		if !active {
			reason = "inactive"
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorKind: kind, ActorID: id, Action: ActLogin, TargetType: "account", TargetID: id, Outcome: "denied", Reason: reason, IP: ip}); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		if lockedNow {
			return nil, ErrLocked
		}
		return nil, ErrBadLogin
	}
	s.tries.clear(key)

	token, err := newToken()
	if err != nil {
		return nil, err
	}
	ttl := staffSession
	if kind == "customer" {
		ttl = clientSession
	}
	exp := now.Add(ttl)
	if _, err := tx.ExecContext(ctx, `INSERT INTO sessions (account_id, token_hash, created_at, expires_at, ip, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6)`, id, hashToken(token), now, exp, ip, truncate(ua, 300)); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET failed_logins = 0, locked_until = NULL, last_login_at = $2 WHERE id = $1`, id, now); err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorKind: kind, ActorID: id, Action: ActLogin, TargetType: "account", TargetID: id, IP: ip}); err != nil {
		return nil, err
	}
	acc, err := scanAccount(tx.QueryRowContext(ctx, `SELECT `+accountCols+` FROM accounts WHERE id = $1`, id))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &LoginResult{Token: token, ExpiresAt: exp, Account: acc}, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Resolve يرجع الممثل من التوكن: جلسة حية + حساب فعال. غلط = Anonymous.
func (s *Service) Resolve(ctx context.Context, token string) (core.Actor, string, bool) {
	if len(token) != 64 {
		return core.Actor{Kind: core.Anonymous}, "", false
	}
	var a core.Actor
	var kind, sid string
	err := s.DB.QueryRowContext(ctx, `SELECT a.id, a.kind, a.is_owner, s.id FROM sessions s JOIN accounts a ON a.id = s.account_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > $2 AND a.active`, hashToken(token), s.Now()).
		Scan(&a.ID, &kind, &a.IsOwner, &sid)
	if err != nil {
		return core.Actor{Kind: core.Anonymous}, "", false
	}
	a.Kind = core.Kind(kind)
	return a, sid, true
}

func (s *Service) Logout(ctx context.Context, a core.Actor, sessionID, ip string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET revoked_at = $3 WHERE id = $1 AND account_id = $2 AND revoked_at IS NULL`, sessionID, a.ID, s.Now()); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActLogout, TargetType: "session", TargetID: sessionID, IP: ip})); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) Get(ctx context.Context, id string) (Account, error) {
	acc, err := scanAccount(s.DB.QueryRowContext(ctx, `SELECT `+accountCols+` FROM accounts WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return acc, ErrNotFound
	}
	return acc, err
}

func (s *Service) ListStaff(ctx context.Context) ([]Account, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+accountCols+` FROM accounts WHERE kind = 'staff' ORDER BY active DESC, display_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ─── إنشاء وإدارة ───

type NewStaff struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Phone       string `json:"phone"`
	Email       string `json:"email"`
	Password    string `json:"password"`
}

func (n *NewStaff) validate() error {
	n.Username = normUsername(n.Username)
	n.DisplayName = httpx.CleanName(n.DisplayName) // L4: بلا حروف اتجاه وصفرية العرض
	n.Email = strings.ToLower(strings.TrimSpace(n.Email))
	if !usernameRe.MatchString(n.Username) {
		return UserError{Msg: "اسم المستخدم: 3–40 حرف إنكليزي صغير أو رقم أو _ أو ."}
	}
	if l := utf8.RuneCountInString(n.DisplayName); l < 2 || l > 80 {
		return UserError{Msg: "الاسم الظاهر: من 2 إلى 80 حرف"}
	}
	if n.Phone != "" {
		if n.Phone = NormPhone(n.Phone); n.Phone == "" {
			return UserError{Msg: "رقم الهاتف لازم عراقي 11 رقم يبدي بـ07"}
		}
	}
	return checkPassword(n.Password, n.Username)
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// translate يحول خطأ قيد القاعدة لرسالة مفهومة.
func translate(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "accounts_username_key"):
		return UserError{Msg: "اسم المستخدم مستعمل"}
	case strings.Contains(msg, "accounts_phone_per_kind"):
		return UserError{Msg: "رقم الهاتف مستعمل بحساب ثاني"}
	case strings.Contains(msg, "accounts_email_per_kind"):
		return UserError{Msg: "الإيميل مستعمل بحساب ثاني"}
	case strings.Contains(msg, "accounts_email_check"):
		return UserError{Msg: "الإيميل مو صحيح"}
	}
	return err
}

func (s *Service) CreateStaff(ctx context.Context, by core.Actor, n NewStaff, ip string) (Account, error) {
	if err := n.validate(); err != nil {
		return Account{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(n.Password), bcryptCost)
	if err != nil {
		return Account{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback()
	acc, err := scanAccount(tx.QueryRowContext(ctx, `INSERT INTO accounts (kind, username, display_name, phone, email, password_hash)
		VALUES ('staff', $1, $2, $3, $4, $5) RETURNING `+accountCols,
		n.Username, n.DisplayName, nullable(n.Phone), nullable(n.Email), string(hash)))
	if err != nil {
		return Account{}, translate(err)
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActCreate, TargetType: "account", TargetID: acc.ID, IP: ip,
		Changes: map[string]any{"username": acc.Username, "displayName": acc.DisplayName, "phone": acc.Phone, "email": acc.Email}})); err != nil {
		return Account{}, err
	}
	return acc, tx.Commit()
}

// lockTarget يقفل حساب الهدف، ويرفض: نفسه، والمالك، وغير الموظف.
func lockTarget(ctx context.Context, tx *sql.Tx, by core.Actor, id string) (Account, error) {
	acc, err := scanAccount(tx.QueryRowContext(ctx, `SELECT `+accountCols+` FROM accounts WHERE id = $1 FOR UPDATE`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return acc, ErrNotFound
	}
	if err != nil {
		return acc, err
	}
	if acc.ID == by.ID {
		return acc, UserError{Msg: "ما تگدر تغيّر حسابك من هنا"}
	}
	if acc.IsOwner {
		return acc, UserError{Msg: "حساب المالك ما يتغيّر من هنا"}
	}
	if acc.Kind != "staff" {
		return acc, ErrNotFound
	}
	return acc, nil
}

func (s *Service) SetActive(ctx context.Context, by core.Actor, id string, active bool, reason, ip string) (Account, error) {
	reason = strings.TrimSpace(reason)
	if !active && utf8.RuneCountInString(reason) < 3 {
		return Account{}, UserError{Msg: "اكتب سبب الإيقاف"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback()
	acc, err := lockTarget(ctx, tx, by, id)
	if err != nil {
		return acc, err
	}
	if acc.Active == active {
		return acc, nil
	}
	now := s.Now()
	if active {
		_, err = tx.ExecContext(ctx, `UPDATE accounts SET active = true, deactivated_at = NULL, deactivated_by = NULL,
			deactivation_reason = NULL, updated_at = $2 WHERE id = $1`, id, now)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE accounts SET active = false, deactivated_at = $2, deactivated_by = $3,
			deactivation_reason = $4, updated_at = $2 WHERE id = $1`, id, now, by.ID, reason)
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE sessions SET revoked_at = $2 WHERE account_id = $1 AND revoked_at IS NULL`, id, now)
		}
	}
	if err != nil {
		return acc, err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActSetActive, TargetType: "account", TargetID: id, IP: ip,
		Reason: reason, Changes: map[string]any{"active": map[string]bool{"old": acc.Active, "new": active}}})); err != nil {
		return acc, err
	}
	if err := tx.Commit(); err != nil {
		return acc, err
	}
	return s.Get(ctx, id)
}

type Contact struct {
	DisplayName string `json:"displayName"`
	Phone       string `json:"phone"`
	Email       string `json:"email"`
}

func normEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// EditContact الإدارة تعدّل اسم الموظف الظاهر وهاتفه وإيميله (القديم: «الإدارة تكتبه من إدارة الموظفين»). مو نفسه ولا المالك.
func (s *Service) EditContact(ctx context.Context, by core.Actor, id string, c Contact, ip string) (Account, error) {
	c.DisplayName = httpx.CleanName(c.DisplayName) // L4
	c.Email = normEmail(c.Email)
	if l := utf8.RuneCountInString(c.DisplayName); l < 2 || l > 80 {
		return Account{}, UserError{Msg: "الاسم الظاهر: من 2 إلى 80 حرف"}
	}
	if c.Phone != "" {
		if c.Phone = NormPhone(c.Phone); c.Phone == "" {
			return Account{}, UserError{Msg: "رقم الهاتف لازم عراقي 11 رقم يبدي بـ07"}
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback()
	acc, err := lockTarget(ctx, tx, by, id)
	if err != nil {
		return acc, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET display_name = $2, phone = $3, email = $4, updated_at = $5 WHERE id = $1`,
		id, c.DisplayName, nullable(c.Phone), nullable(c.Email), s.Now()); err != nil {
		return acc, translate(err)
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	ch := map[string]any{}
	if acc.DisplayName != c.DisplayName {
		ch["displayName"] = map[string]string{"old": acc.DisplayName, "new": c.DisplayName}
	}
	if str(acc.Phone) != c.Phone {
		ch["phone"] = map[string]string{"old": str(acc.Phone), "new": c.Phone}
	}
	if str(acc.Email) != c.Email {
		ch["email"] = map[string]string{"old": str(acc.Email), "new": c.Email}
	}
	if len(ch) > 0 {
		if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActContact, TargetType: "account", TargetID: id, IP: ip, Changes: ch})); err != nil {
			return acc, err
		}
	}
	if err := tx.Commit(); err != nil {
		return acc, err
	}
	return s.Get(ctx, id)
}

// SetOwnEmail الموظف يضيف إيميله أو يغيّره أو يشيله (فاضي).
func (s *Service) SetOwnEmail(ctx context.Context, a core.Actor, email, ip string) (Account, error) {
	email = normEmail(email)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback()
	var old sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT email FROM accounts WHERE id = $1 AND kind = 'staff' FOR UPDATE`, a.ID).Scan(&old); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Account{}, ErrNotFound
		}
		return Account{}, err
	}
	if old.String == email {
		return s.Get(ctx, a.ID)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET email = $2, updated_at = $3 WHERE id = $1`, a.ID, nullable(email), s.Now()); err != nil {
		return Account{}, translate(err)
	}
	if err := audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActOwnEmail, TargetType: "account", TargetID: a.ID, IP: ip,
		Changes: map[string]any{"email": map[string]string{"old": old.String, "new": email}}})); err != nil {
		return Account{}, err
	}
	if err := tx.Commit(); err != nil {
		return Account{}, err
	}
	return s.Get(ctx, a.ID)
}

func (s *Service) ResetPassword(ctx context.Context, by core.Actor, id, password, ip string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	acc, err := lockTarget(ctx, tx, by, id)
	if err != nil {
		return err
	}
	if err := checkPassword(password, acc.Username); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return err
	}
	now := s.Now()
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET password_hash = $2, failed_logins = 0, locked_until = NULL, updated_at = $3 WHERE id = $1`, id, string(hash), now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET revoked_at = $2 WHERE account_id = $1 AND revoked_at IS NULL`, id, now); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActReset, TargetType: "account", TargetID: id, IP: ip})); err != nil {
		return err
	}
	return tx.Commit()
}

// ChangeOwnPassword يحتاج القديمة. ينهي كل الجلسات الثانية ويبقي الحالية.
func (s *Service) ChangeOwnPassword(ctx context.Context, a core.Actor, sessionID, oldPw, newPw, ip string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var username, hash string
	if err := tx.QueryRowContext(ctx, `SELECT username, password_hash FROM accounts WHERE id = $1 FOR UPDATE`, a.ID).Scan(&username, &hash); err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(oldPw)) != nil {
		return UserError{Msg: "كلمة السر الحالية غلط"}
	}
	if oldPw == newPw {
		return UserError{Msg: "كلمة السر الجديدة نفس القديمة"}
	}
	if err := checkPassword(newPw, username); err != nil {
		return err
	}
	nh, err := bcrypt.GenerateFromPassword([]byte(newPw), bcryptCost)
	if err != nil {
		return err
	}
	now := s.Now()
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET password_hash = $2, updated_at = $3 WHERE id = $1`, a.ID, string(nh), now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET revoked_at = $3 WHERE account_id = $1 AND id <> $2 AND revoked_at IS NULL`, a.ID, sessionID, now); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActPassword, TargetType: "account", TargetID: a.ID, IP: ip})); err != nil {
		return err
	}
	return tx.Commit()
}

// EnsureOwner يفتح حساب المالك أول مرة بس (لو ماكو مالك). ما يغيّر مالك موجود.
func (s *Service) EnsureOwner(ctx context.Context, username, displayName, password string) (bool, error) {
	var exists bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE is_owner)`).Scan(&exists); err != nil || exists {
		return false, err
	}
	n := NewStaff{Username: username, DisplayName: displayName, Password: password}
	if err := n.validate(); err != nil {
		return false, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(n.Password), bcryptCost)
	if err != nil {
		return false, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// مراجعة الهجوم L18: أكثر من سيرفر يشتغل سوا أول مرة — واحد يفتح المالك والباقي يستنون ويشوفونه (مو «اسم المستخدم مستعمل»)
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('bootstrap_owner'))`); err != nil {
		return false, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE is_owner)`).Scan(&exists); err != nil || exists {
		return false, err
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO accounts (kind, username, display_name, password_hash, is_owner)
		VALUES ('staff', $1, $2, $3, true) RETURNING id`, n.Username, n.DisplayName, string(hash)).Scan(&id); err != nil {
		return false, translate(err)
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorKind: "system", Action: ActCreate, TargetType: "account", TargetID: id, Reason: "bootstrap_owner"}); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
