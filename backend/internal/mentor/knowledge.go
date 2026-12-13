package mentor

import (
	"net/url"
	"strings"
	"time"
)

// KnowledgeSource locates the evidence supporting a knowledge article.
type KnowledgeSource struct {
	Title     string `json:"title"`
	Reference string `json:"reference"`
	URL       string `json:"url,omitempty"`
}

type KnowledgeInput struct {
	Title   string            `json:"title"`
	Content string            `json:"content"`
	Sources []KnowledgeSource `json:"sources"`
}

type KnowledgeArticle struct {
	ID string `json:"id"`
	KnowledgeInput
	Mentor    string    `json:"mentor"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (in KnowledgeInput) Validate() error {
	if strings.TrimSpace(in.Title) == "" || !ValidText(in.Title, 180) || strings.TrimSpace(in.Content) == "" || !ValidText(in.Content, 20000) {
		return Invalid("укажите название до 180 и текст до 20000 символов")
	}
	if len(in.Sources) < 1 || len(in.Sources) > 20 {
		return Invalid("укажите от 1 до 20 источников")
	}
	for _, source := range in.Sources {
		if strings.TrimSpace(source.Title) == "" || !ValidText(source.Title, 300) || strings.TrimSpace(source.Reference) == "" || !ValidText(source.Reference, 500) {
			return Invalid("у источника нужны название и точный пункт или страница")
		}
		if source.URL != "" {
			u, err := url.Parse(source.URL)
			if !ValidText(source.URL, 2000) || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
				return Invalid("ссылка источника должна быть HTTP или HTTPS без учётных данных")
			}
		}
	}
	return nil
}

func NewKnowledgeArticle(in KnowledgeInput, u User, at time.Time) (KnowledgeArticle, error) {
	if u.Role != Mentor {
		return KnowledgeArticle{}, ErrForbidden
	}
	if err := in.Validate(); err != nil {
		return KnowledgeArticle{}, err
	}
	return KnowledgeArticle{ID: ID(), KnowledgeInput: in, Mentor: u.Login, Version: 1, CreatedAt: at, UpdatedAt: at}, nil
}

func (a *KnowledgeArticle) Update(in KnowledgeInput, u User, version int64, at time.Time) error {
	if u.Role != Mentor || u.Login != a.Mentor {
		return ErrForbidden
	}
	if version != a.Version {
		return ErrConflict
	}
	if err := in.Validate(); err != nil {
		return err
	}
	a.KnowledgeInput = in
	a.Version++
	a.UpdatedAt = at
	return nil
}
