// Package threadspublisher posts new JobHub vacancies to the JobHub Threads
// account through the official Threads API.
package threadspublisher

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

type API interface {
	Me(ctx context.Context, token string) (Profile, error)
	CreateContainer(ctx context.Context, token, userID string, post Post) (string, error)
	Publish(ctx context.Context, token, userID, containerID string) (string, error)
	Refresh(ctx context.Context, token string) (string, time.Duration, error)
}

type Store interface {
	Claim(ctx context.Context) (*Vacancy, error)
	MarkSent(ctx context.Context, jobID, mediaID string) error
	MarkFailed(ctx context.Context, jobID, code string) error
	Release(ctx context.Context, jobID string) error
	Token(ctx context.Context) (string, time.Time, bool, error)
	SaveToken(ctx context.Context, token string, expiresIn time.Duration) error
}

type Config struct {
	Links    Links
	TopicTag string
	// Batch is how many vacancies one run posts.
	Batch int
	// EnvToken is the token from the environment. It is stored in the
	// database on first use; after that the stored, refreshed token wins and
	// EnvToken is used only if the stored one stops working.
	EnvToken string
	// RefreshEvery is how often the 60-day token is renewed.
	RefreshEvery time.Duration
	// PublishDelay is the pause between preparing and publishing a post.
	PublishDelay time.Duration
}

type Publisher struct {
	API    API
	Store  Store
	Config Config
	Logger *slog.Logger
	Now    func() time.Time
	Sleep  func(context.Context, time.Duration) error
}

type Result struct {
	Account string
	Sent    int
	Failed  int
	Unknown int
}

// RunOnce posts up to Config.Batch vacancies.
func (p *Publisher) RunOnce(ctx context.Context) (Result, error) {
	token, profile, err := p.token(ctx)
	if err != nil {
		return Result{}, err
	}
	res := Result{Account: profile.Username}
	batch := p.Config.Batch
	if batch <= 0 {
		batch = 1
	}
	for i := 0; i < batch; i++ {
		if i > 0 {
			if err := p.sleep(ctx, 5*time.Second); err != nil {
				return res, err
			}
		}
		job, err := p.Store.Claim(ctx)
		if err != nil {
			return res, err
		}
		if job == nil {
			break
		}
		post := Post{Text: FormatPost(*job, p.Config.Links), Attachment: FormatAttachment(*job), TopicTag: p.Config.TopicTag}
		mediaID, known, err := p.post(ctx, token, profile.ID, post)
		if err == nil {
			// The links go in a comment under the post. The post is already
			// public, so a failed comment is only logged.
			reply := Post{Text: FormatReply(*job, p.Config.Links), ReplyTo: mediaID}
			if _, _, replyErr := p.post(ctx, token, profile.ID, reply); replyErr != nil {
				p.logger().Warn("threads link comment failed", "job_id", job.ID, "error", replyErr.Error())
			}
		}
		switch {
		case err == nil:
			if err := p.Store.MarkSent(ctx, job.ID, mediaID); err != nil {
				return res, err
			}
			res.Sent++
			p.logger().Info("threads post published", "job_id", job.ID, "media_id", mediaID)
		case errors.Is(err, ErrTokenInvalid):
			_ = p.Store.Release(ctx, job.ID)
			return res, err
		case known:
			res.Failed++
			if markErr := p.Store.MarkFailed(ctx, job.ID, err.Error()); markErr != nil {
				return res, markErr
			}
			p.logger().Warn("threads post refused", "job_id", job.ID, "error", err.Error())
		default:
			// The publish call may have gone through: keep the claim so the
			// vacancy is not posted twice, and say so in the log.
			res.Unknown++
			p.logger().Error("threads post outcome unknown; left as sending", "job_id", job.ID, "error", err.Error())
		}
	}
	return res, nil
}

// post prepares and publishes one post. known reports whether a failure is
// certain to have left nothing public.
func (p *Publisher) post(ctx context.Context, token, userID string, post Post) (mediaID string, known bool, err error) {
	containerID, err := p.API.CreateContainer(ctx, token, userID, post)
	if err != nil {
		// A container that was not published is never shown.
		return "", true, err
	}
	delay := p.Config.PublishDelay
	if delay <= 0 {
		delay = 3 * time.Second
	}
	if err := p.sleep(ctx, delay); err != nil {
		return "", true, err
	}
	mediaID, err = p.API.Publish(ctx, token, userID, containerID)
	if err != nil {
		var apiErr *APIError
		return "", errors.As(err, &apiErr) || errors.Is(err, ErrTokenInvalid), err
	}
	return mediaID, true, nil
}

// token returns a working token, storing and renewing it as needed.
func (p *Publisher) token(ctx context.Context) (string, Profile, error) {
	stored, refreshedAt, ok, err := p.Store.Token(ctx)
	if err != nil {
		return "", Profile{}, err
	}
	token := stored
	if !ok {
		if p.Config.EnvToken == "" {
			return "", Profile{}, errors.New("no Threads token: set THREADS_ACCESS_TOKEN")
		}
		token = p.Config.EnvToken
	}
	profile, err := p.API.Me(ctx, token)
	if errors.Is(err, ErrTokenInvalid) && ok && p.Config.EnvToken != "" && p.Config.EnvToken != stored {
		// The stored token stopped working; a newer one may be in the environment.
		token = p.Config.EnvToken
		ok = false
		profile, err = p.API.Me(ctx, token)
	}
	if err != nil {
		return "", Profile{}, err
	}
	if !ok {
		if err := p.Store.SaveToken(ctx, token, 0); err != nil {
			return "", Profile{}, err
		}
		return token, profile, nil
	}
	every := p.Config.RefreshEvery
	if every <= 0 {
		every = 7 * 24 * time.Hour
	}
	if p.now().Sub(refreshedAt) >= every {
		fresh, expiresIn, err := p.API.Refresh(ctx, token)
		if err != nil {
			p.logger().Warn("threads token refresh failed; using the current token", "error", err.Error())
			return token, profile, nil
		}
		if err := p.Store.SaveToken(ctx, fresh, expiresIn); err != nil {
			return "", Profile{}, err
		}
		p.logger().Info("threads token refreshed", "expires_in_days", int(expiresIn.Hours()/24))
		token = fresh
	}
	return token, profile, nil
}

func (p *Publisher) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Publisher) sleep(ctx context.Context, d time.Duration) error {
	if p.Sleep != nil {
		return p.Sleep(ctx, d)
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (p *Publisher) logger() *slog.Logger {
	if p.Logger != nil {
		return p.Logger
	}
	return slog.Default()
}
