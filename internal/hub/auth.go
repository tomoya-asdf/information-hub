package hub

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const SessionLifetime = 7 * 24 * time.Hour

type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

type UserInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role,omitempty"`
}

type APIKey struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
	Token     string    `json:"token,omitempty"`
}

func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func EqualSecret(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(digest(a)), []byte(digest(b))) == 1
}

func (s *Store) NewUser(ctx context.Context, actor string, input UserInput, first bool) (User, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 || len(input.Password) < 12 || len(input.Password) > 72 {
		return User{}, Invalid("メールアドレスと12〜72バイトのパスワードを入力してください")
	}
	if first {
		input.Role = "admin"
	}
	if input.Role != "admin" && input.Role != "editor" && input.Role != "viewer" {
		return User{}, Invalid("ロールを選択してください")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	user := User{ID: id(), Email: email, Role: input.Role}
	err = s.Mutate(ctx, func(tx pgx.Tx) error {
		if first {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM users)`).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return Conflict("初回設定は完了しています")
			}
			actor = email
		}
		if err := tx.QueryRow(ctx, `INSERT INTO users(id,email,password_hash,role) VALUES($1,$2,$3,$4) RETURNING created_at`, user.ID, user.Email, string(hash), user.Role).Scan(&user.CreatedAt); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "user.create", email)
	})
	return user, err
}

func (s *Store) Login(ctx context.Context, in UserInput) (User, string, error) {
	user := User{}
	var hash string
	err := s.Pool.QueryRow(ctx, `SELECT id,email,role,created_at,password_hash FROM users WHERE email=$1`, strings.ToLower(strings.TrimSpace(in.Email))).Scan(&user.ID, &user.Email, &user.Role, &user.CreatedAt, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return user, "", err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		hash = "$2a$10$u1EOJgZdrQXkQi78PIgnIu4DyG2cuSI3RYTfyAhnAFGTuN6ifYErW"
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil || err != nil {
		return User{}, "", &Error{401, "メールアドレスまたはパスワードが一致しません"}
	}
	token, err := s.Session(ctx, user.ID)
	return user, token, err
}

func (s *Store) Session(ctx context.Context, userID string) (string, error) {
	token := Token()
	if _, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at<=now()`); err != nil {
		return "", err
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,$3)`, digest(token), userID, time.Now().Add(SessionLifetime))
	return token, err
}

func (s *Store) Logout(ctx context.Context, token string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, digest(token))
	return err
}

func (s *Store) Authenticate(ctx context.Context, token string, key bool) (User, error) {
	if token == "" {
		return User{}, &Error{401, "認証が必要です"}
	}
	var user User
	query := `SELECT u.id,u.email,u.role,u.created_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now()`
	if key {
		query = `SELECT u.id,u.email,CASE WHEN u.role='viewer' THEN 'viewer' ELSE k.role END,u.created_at FROM api_keys k JOIN users u ON u.id=k.user_id WHERE k.token_hash=$1`
	}
	err := s.Pool.QueryRow(ctx, query, digest(token)).Scan(&user.ID, &user.Email, &user.Role, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, &Error{401, "認証情報の有効期限または値を確認してください"}
	}
	return user, err
}

func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,email,role,created_at FROM users ORDER BY email`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (User, error) {
		var u User
		err := row.Scan(&u.ID, &u.Email, &u.Role, &u.CreatedAt)
		return u, err
	})
}

func (s *Store) EditUser(ctx context.Context, actor User, key, role, password string) error {
	if role != "admin" && role != "editor" && role != "viewer" {
		return Invalid("ロールを選択してください")
	}
	if actor.ID == key && role != "admin" {
		return Conflict("自分の管理者権限は変更できません")
	}
	var hash []byte
	if password != "" {
		if len(password) < 12 || len(password) > 72 {
			return Invalid("12〜72バイトのパスワードを入力してください")
		}
		var err error
		hash, err = bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
	}
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		var email string
		if err := tx.QueryRow(ctx, `UPDATE users SET role=$2,password_hash=coalesce(nullif($3,''),password_hash) WHERE id=$1 RETURNING email`, key, role, string(hash)).Scan(&email); err != nil {
			return err
		}
		if len(hash) > 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, key); err != nil {
				return err
			}
		}
		if err := ensureAdministrator(ctx, tx); err != nil {
			return err
		}
		return audit(ctx, tx, actor.Email, "user.update", email)
	})
}

func (s *Store) DeleteUser(ctx context.Context, actor User, key string) error {
	if actor.ID == key {
		return Conflict("自分のユーザーは削除できません")
	}
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		var email string
		if err := tx.QueryRow(ctx, `DELETE FROM users WHERE id=$1 RETURNING email`, key).Scan(&email); err != nil {
			return err
		}
		if err := ensureAdministrator(ctx, tx); err != nil {
			return err
		}
		return audit(ctx, tx, actor.Email, "user.delete", email)
	})
}

func ensureAdministrator(ctx context.Context, tx pgx.Tx) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM users WHERE role='admin')`).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return Conflict("管理者が1人以上必要です")
	}
	return nil
}

func (s *Store) APIKeys(ctx context.Context, user string) ([]APIKey, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,name,role,created_at FROM api_keys WHERE user_id=$1 ORDER BY created_at DESC`, user)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (APIKey, error) {
		var k APIKey
		err := row.Scan(&k.ID, &k.Name, &k.Role, &k.CreatedAt)
		return k, err
	})
}

func (s *Store) NewAPIKey(ctx context.Context, user User, in APIKey) (APIKey, error) {
	if !validateName(in.Name) || in.Role != "viewer" && in.Role != "editor" || user.Role == "viewer" && in.Role != "viewer" {
		return APIKey{}, Invalid("API キーの名前または権限が無効です")
	}
	key := APIKey{ID: id(), Name: in.Name, Role: in.Role, Token: "ih_" + Token()}
	err := s.Mutate(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO api_keys(id,name,role,token_hash,user_id) VALUES($1,$2,$3,$4,$5) RETURNING created_at`, key.ID, key.Name, key.Role, digest(key.Token), user.ID).Scan(&key.CreatedAt); err != nil {
			return err
		}
		return audit(ctx, tx, user.Email, "api_key.create", key.ID)
	})
	return key, err
}

func (s *Store) DeleteAPIKey(ctx context.Context, user User, key string) error {
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `DELETE FROM api_keys WHERE id=$1 AND user_id=$2`, key, user.ID)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return Missing("API キーが見つかりません")
		}
		return audit(ctx, tx, user.Email, "api_key.delete", key)
	})
}
