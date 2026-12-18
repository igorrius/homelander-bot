package domain

import (
	"context"
	"errors"
)

// Updates of a project (§9) are Feed posts linked to it: the Project team or an admin writes one on the project
// page; it is published at once with the Feed's labels and important flag, and shows on the project page and in
// the Feed. While the Feed is off there are none.

// projectUpdatesShown is how many updates a project page lists.
const projectUpdatesShown = 20

// UpdateInput is an update of a project: its text, the labels it goes to in Telegram and whether it is important.
type UpdateInput struct {
	Body      string
	LabelIDs  []int64
	Important bool
}

// FeedOn reports whether the Feed module is on, so updates can be written and shown.
func (s *ProjectService) FeedOn(ctx context.Context) (bool, error) {
	if s.Feed == nil {
		return false, nil
	}
	return s.Modules.Enabled(ctx, FeedCode)
}

// PostUpdate publishes an update of a published project as a Feed post linked to it. The Project tick or an
// admin; a team member not on a finished project.
func (s *ProjectService) PostUpdate(ctx context.Context, id int64, in UpdateInput, u User, a Actor) (FeedPost, error) {
	var post FeedPost
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectEdit)
		if err != nil {
			return err
		}
		if !p.Published() {
			return ErrProjectDraft
		}
		if s.Feed == nil {
			return ErrModuleOff
		}
		if post, err = s.Feed.PublishProjectUpdate(ctx, p, in, a); err != nil {
			return err
		}
		if s.Requests == nil {
			return nil
		}
		var skip []int64 // the people the post reached through its labels already
		if s.Notifier != nil && len(post.LabelIDs) > 0 {
			places, err := s.Notifier.LabelPlaces(ctx, post.LabelIDs)
			if err != nil {
				return err
			}
			for _, pl := range places {
				if pl.User != 0 {
					skip = append(skip, pl.User)
				}
			}
		}
		return s.Requests.ProjectUpdatePosted(ctx, p, post, u, skip)
	})
	return post, err
}

// Updates returns a project's updates, newest first, for anyone who may see it; none while the Feed is off.
func (s *ProjectService) Updates(ctx context.Context, id int64, u User) ([]FeedPost, error) {
	p, _, err := s.authorize(ctx, id, u, OpProjectView)
	if err != nil {
		return nil, err
	}
	if on, err := s.FeedOn(ctx); err != nil || !on {
		return []FeedPost{}, err
	}
	return s.R.Feed.ByProject(ctx, p.ID, projectUpdatesShown)
}

// PublishProjectUpdate creates and publishes at once a post linked to project p, with the Feed's checks, labels and
// important flag (pinned in Telegram like any important post). The caller checked who may write it.
func (s *FeedService) PublishProjectUpdate(ctx context.Context, p Project, in UpdateInput, a Actor) (FeedPost, error) {
	if err := s.Modules.Require(ctx, FeedCode); err != nil {
		return FeedPost{}, err
	}
	var post FeedPost
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		labels := in.LabelIDs
		created, err := s.Create(ctx, PostInput{Body: in.Body, LabelIDs: &labels, Important: &in.Important, ProjectID: &p.ID}, a)
		if err != nil {
			return err
		}
		post, err = s.Publish(ctx, created.ID, created.LabelIDs, a)
		return err
	})
	return post, err
}

// projectTitle is the title of the project a post is an update of; "" when it is not one (or the project is gone).
func (s *FeedService) projectTitle(ctx context.Context, p FeedPost) string {
	if p.ProjectID == nil {
		return ""
	}
	pr, err := s.R.Projects.Get(ctx, *p.ProjectID)
	if errors.Is(err, ErrNotFound) || err != nil {
		return ""
	}
	return pr.Title
}

// UpdateOf returns the project a Feed post is an update of, for the Feed's link to it: only a published project
// while the projects module is on; false otherwise.
func (s *ProjectService) UpdateOf(ctx context.Context, p FeedPost) (Project, bool) {
	if p.ProjectID == nil {
		return Project{}, false
	}
	if on, err := s.Modules.Enabled(ctx, ProjectsCode); err != nil || !on {
		return Project{}, false
	}
	pr, err := s.R.Projects.Get(ctx, *p.ProjectID)
	if err != nil || !pr.Published() {
		return Project{}, false
	}
	return pr, true
}
