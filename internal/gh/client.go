// Package gh fetches pull requests, issues, diffs, timelines, and media using the user's gh CLI auth.
package gh

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/auth"
	"github.com/devxdh/ghsp/internal/store"
)

// Client wraps go-gh REST and GraphQL clients using the user's active gh auth.
type Client struct {
	gql        *api.GraphQLClient
	rest       *api.RESTClient
	httpClient *http.Client
	token      string
}

// NewClient initializes a GitHub client using the user's gh CLI authentication.
func NewClient() (*Client, error) {
	gql, err := api.DefaultGraphQLClient()
	if err != nil {
		return nil, fmt.Errorf("init gh graphql client: %w", err)
	}
	rest, err := api.DefaultRESTClient()
	if err != nil {
		return nil, fmt.Errorf("init gh rest client: %w", err)
	}
	token, _ := auth.TokenForHost("github.com")
	return &Client{
		gql:        gql,
		rest:       rest,
		httpClient: newSafeHTTPClient(30 * time.Second),
		token:      token,
	}, nil
}

// Token returns the resolved GitHub token for asset downloads.
func (c *Client) Token() string {
	return c.token
}

type gqlActor struct {
	Typename string `json:"__typename"`
	Login    string `json:"login"`
}

func actorLogin(a *gqlActor) (string, string) {
	if a == nil || a.Login == "" {
		return "ghost", "Unknown"
	}
	return a.Login, a.Typename
}

type gqlLabel struct {
	Name        string `json:"name"`
	Color       string `json:"color"`
	Description string `json:"description"`
}

type pageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

type gqlEditNode struct {
	ID        string     `json:"id"`
	EditedAt  time.Time  `json:"editedAt"`
	Diff      string     `json:"diff"`
	DeletedAt *time.Time `json:"deletedAt"`
	Editor    *gqlActor  `json:"editor"`
}

func appendEditEvents(dst []store.TimelineEvent, target string, edits []gqlEditNode) []store.TimelineEvent {
	for _, ed := range edits {
		if strings.TrimSpace(ed.Diff) == "" && ed.DeletedAt == nil {
			continue
		}
		editor, editorType := actorLogin(ed.Editor)
		detail := target
		if ed.DeletedAt != nil {
			detail += " (edit deleted at " + ed.DeletedAt.Format(time.RFC3339) + ")"
		}
		dst = append(dst, store.TimelineEvent{
			ID:        ed.ID,
			Kind:      store.EventEdit,
			CreatedAt: ed.EditedAt,
			Actor:     editor,
			ActorType: editorType,
			Action:    "edited",
			Detail:    detail,
			Body:      ed.Diff,
		})
	}
	return dst
}

// FetchPR retrieves a PR, its chronological timeline, diff/patch, commit patches, and CI checks.
func (c *Client) FetchPR(owner, repo string, number int) (*store.ArchivedItem, string, string, map[string][]byte, error) {
	const query = `
query($owner: String!, $repo: String!, $number: Int!) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $number) {
      number
      title
      body
      bodyHTML
      state
      url
      createdAt
      updatedAt
      closedAt
      mergedAt
      isCrossRepository
      headRefName
      baseRefName
      headRefOid
      baseRefOid
      authorAssociation
      author { __typename login }
      labels(first: 100) {
        nodes { name color description }
      }
      userContentEdits(first: 20) {
        nodes {
          id
          editedAt
          diff
          deletedAt
          editor { __typename login }
        }
      }
      commits(last: 1) {
        nodes {
          commit {
            statusCheckRollup {
              contexts(first: 100) {
                nodes {
                  __typename
                  ... on CheckRun {
                    name
                    status
                    conclusion
                    detailsUrl
                  }
                  ... on StatusContext {
                    context
                    state
                    targetUrl
                  }
                }
              }
            }
          }
        }
      }
    }
  }
}`

	var resp struct {
		Repository struct {
			PullRequest *struct {
				Number            int        `json:"number"`
				Title             string     `json:"title"`
				Body              string     `json:"body"`
				BodyHTML          string     `json:"bodyHTML"`
				State             string     `json:"state"`
				URL               string     `json:"url"`
				CreatedAt         time.Time  `json:"createdAt"`
				UpdatedAt         time.Time  `json:"updatedAt"`
				ClosedAt          *time.Time `json:"closedAt"`
				MergedAt          *time.Time `json:"mergedAt"`
				IsCrossRepository bool       `json:"isCrossRepository"`
				HeadRefName       string     `json:"headRefName"`
				BaseRefName       string     `json:"baseRefName"`
				HeadRefOid        string     `json:"headRefOid"`
				BaseRefOid        string     `json:"baseRefOid"`
				AuthorAssociation string     `json:"authorAssociation"`
				Author            *gqlActor  `json:"author"`
				Labels            struct {
					Nodes []gqlLabel `json:"nodes"`
				} `json:"labels"`
				UserContentEdits struct {
					Nodes []gqlEditNode `json:"nodes"`
				} `json:"userContentEdits"`
				Commits struct {
					Nodes []struct {
						Commit struct {
							StatusCheckRollup *struct {
								Contexts struct {
									Nodes []struct {
										Typename   string `json:"__typename"`
										Name       string `json:"name"`
										Status     string `json:"status"`
										Conclusion string `json:"conclusion"`
										DetailsURL string `json:"detailsUrl"`
										Context    string `json:"context"`
										State      string `json:"state"`
										TargetURL  string `json:"targetUrl"`
									} `json:"nodes"`
								} `json:"contexts"`
							} `json:"statusCheckRollup"`
						} `json:"commit"`
					} `json:"nodes"`
				} `json:"commits"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}

	vars := map[string]any{"owner": owner, "repo": repo, "number": number}
	if err := c.gql.Do(query, vars, &resp); err != nil {
		return nil, "", "", nil, fmt.Errorf("fetch PR %s/%s#%d: %w", owner, repo, number, err)
	}
	pr := resp.Repository.PullRequest
	if pr == nil {
		return nil, "", "", nil, fmt.Errorf("PR %s/%s#%d not found", owner, repo, number)
	}

	login, actorType := actorLogin(pr.Author)
	item := &store.ArchivedItem{
		Kind:              store.KindPR,
		Owner:             owner,
		Repo:              repo,
		Number:            pr.Number,
		Title:             pr.Title,
		Body:              pr.Body,
		BodyHTML:          pr.BodyHTML,
		State:             pr.State,
		URL:               pr.URL,
		Author:            login,
		AuthorType:        actorType,
		AuthorAssociation: pr.AuthorAssociation,
		CreatedAt:         pr.CreatedAt,
		UpdatedAt:         pr.UpdatedAt,
		ClosedAt:          pr.ClosedAt,
		MergedAt:          pr.MergedAt,
		ArchivedAt:        time.Now().UTC(),
		HeadRef:           pr.HeadRefName,
		BaseRef:           pr.BaseRefName,
		HeadSHA:           pr.HeadRefOid,
		BaseSHA:           pr.BaseRefOid,
		IsFork:            pr.IsCrossRepository,
	}
	for _, l := range pr.Labels.Nodes {
		item.Labels = append(item.Labels, store.Label{
			Name: l.Name, Color: l.Color, Description: l.Description,
		})
	}
	if len(pr.Commits.Nodes) > 0 && pr.Commits.Nodes[0].Commit.StatusCheckRollup != nil {
		for _, ctx := range pr.Commits.Nodes[0].Commit.StatusCheckRollup.Contexts.Nodes {
			if ctx.Typename == "CheckRun" {
				item.Checks = append(item.Checks, store.CheckRun{
					Name:       ctx.Name,
					Status:     ctx.Status,
					Conclusion: ctx.Conclusion,
					DetailsURL: ctx.DetailsURL,
				})
			} else if ctx.Typename == "StatusContext" {
				item.Checks = append(item.Checks, store.CheckRun{
					Name:       ctx.Context,
					Status:     ctx.State,
					Conclusion: ctx.State,
					DetailsURL: ctx.TargetURL,
				})
			}
		}
	}

	// Fetch paginated comments, reviews, review threads, and timeline events.
	comments, err := c.fetchPRComments(owner, repo, number)
	if err != nil {
		return nil, "", "", nil, err
	}
	reviews, err := c.fetchPRReviews(owner, repo, number)
	if err != nil {
		return nil, "", "", nil, err
	}
	threadComments, err := c.fetchPRReviewThreads(owner, repo, number)
	if err != nil {
		return nil, "", "", nil, err
	}
	timelineEvents, commitSHAs, forcePushes, err := c.fetchPRTimeline(owner, repo, number)
	if err != nil {
		return nil, "", "", nil, err
	}

	item.Timeline = append(item.Timeline, comments...)
	item.Timeline = append(item.Timeline, reviews...)
	item.Timeline = append(item.Timeline, threadComments...)
	item.Timeline = append(item.Timeline, timelineEvents...)
	item.Timeline = appendEditEvents(item.Timeline, "PR description", pr.UserContentEdits.Nodes)
	sortTimeline(item.Timeline)

	// Fetch raw PR diff and patch.
	diffText, _ := c.fetchRawAccept(fmt.Sprintf("repos/%s/%s/pulls/%d", owner, repo, number), "application/vnd.github.v3.diff")
	patchText, _ := c.fetchRawAccept(fmt.Sprintf("repos/%s/%s/pulls/%d", owner, repo, number), "application/vnd.github.v3.patch")

	// Fetch commit patches and force-push compare diffs with bounded concurrency.
	type patchJob struct {
		relPath string
		apiPath string
		accept  string
	}
	var jobs []patchJob
	seenSHA := make(map[string]struct{})
	for _, sha := range commitSHAs {
		if sha == "" {
			continue
		}
		if _, ok := seenSHA[sha]; ok {
			continue
		}
		seenSHA[sha] = struct{}{}
		jobs = append(jobs, patchJob{
			relPath: fmt.Sprintf("commits/%s.patch", sha),
			apiPath: fmt.Sprintf("repos/%s/%s/commits/%s", owner, repo, sha),
			accept:  "application/vnd.github.v3.patch",
		})
	}
	for _, fp := range forcePushes {
		if fp.BeforeCommit == "" || fp.AfterCommit == "" {
			continue
		}
		jobs = append(jobs, patchJob{
			relPath: fmt.Sprintf("commits/forcepush-%s..%s.diff", shortSHA(fp.BeforeCommit), shortSHA(fp.AfterCommit)),
			apiPath: fmt.Sprintf("repos/%s/%s/compare/%s...%s", owner, repo, fp.BeforeCommit, fp.AfterCommit),
			accept:  "application/vnd.github.v3.diff",
		})
	}

	commitPatches := make(map[string][]byte)
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, job := range jobs {
		wg.Add(1)
		go func(j patchJob) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if body, err := c.fetchRawAccept(j.apiPath, j.accept); err == nil && body != "" {
				mu.Lock()
				commitPatches[j.relPath] = []byte(body)
				mu.Unlock()
			}
		}(job)
	}
	wg.Wait()

	return item, diffText, patchText, commitPatches, nil
}

// FetchIssue retrieves an Issue, its labels, and its chronological comments and timeline.
func (c *Client) FetchIssue(owner, repo string, number int) (*store.ArchivedItem, error) {
	const query = `
query($owner: String!, $repo: String!, $number: Int!) {
  repository(owner: $owner, name: $repo) {
    issue(number: $number) {
      number
      title
      body
      bodyHTML
      state
      url
      createdAt
      updatedAt
      closedAt
      authorAssociation
      author { __typename login }
      labels(first: 100) {
        nodes { name color description }
      }
      userContentEdits(first: 20) {
        nodes {
          id
          editedAt
          diff
          deletedAt
          editor { __typename login }
        }
      }
    }
  }
}`

	var resp struct {
		Repository struct {
			Issue *struct {
				Number            int        `json:"number"`
				Title             string     `json:"title"`
				Body              string     `json:"body"`
				BodyHTML          string     `json:"bodyHTML"`
				State             string     `json:"state"`
				URL               string     `json:"url"`
				CreatedAt         time.Time  `json:"createdAt"`
				UpdatedAt         time.Time  `json:"updatedAt"`
				ClosedAt          *time.Time `json:"closedAt"`
				AuthorAssociation string     `json:"authorAssociation"`
				Author            *gqlActor  `json:"author"`
				Labels            struct {
					Nodes []gqlLabel `json:"nodes"`
				} `json:"labels"`
				UserContentEdits struct {
					Nodes []gqlEditNode `json:"nodes"`
				} `json:"userContentEdits"`
			} `json:"issue"`
		} `json:"repository"`
	}

	vars := map[string]any{"owner": owner, "repo": repo, "number": number}
	if err := c.gql.Do(query, vars, &resp); err != nil {
		return nil, fmt.Errorf("fetch issue %s/%s#%d: %w", owner, repo, number, err)
	}
	iss := resp.Repository.Issue
	if iss == nil {
		return nil, fmt.Errorf("issue %s/%s#%d not found", owner, repo, number)
	}

	login, actorType := actorLogin(iss.Author)
	item := &store.ArchivedItem{
		Kind:              store.KindIssue,
		Owner:             owner,
		Repo:              repo,
		Number:            iss.Number,
		Title:             iss.Title,
		Body:              iss.Body,
		BodyHTML:          iss.BodyHTML,
		State:             iss.State,
		URL:               iss.URL,
		Author:            login,
		AuthorType:        actorType,
		AuthorAssociation: iss.AuthorAssociation,
		CreatedAt:         iss.CreatedAt,
		UpdatedAt:         iss.UpdatedAt,
		ClosedAt:          iss.ClosedAt,
		ArchivedAt:        time.Now().UTC(),
	}
	for _, l := range iss.Labels.Nodes {
		item.Labels = append(item.Labels, store.Label{
			Name: l.Name, Color: l.Color, Description: l.Description,
		})
	}

	comments, err := c.fetchIssueComments(owner, repo, number)
	if err != nil {
		return nil, err
	}
	events, err := c.fetchIssueTimeline(owner, repo, number)
	if err != nil {
		return nil, err
	}

	item.Timeline = append(item.Timeline, comments...)
	item.Timeline = append(item.Timeline, events...)
	item.Timeline = appendEditEvents(item.Timeline, "issue description", iss.UserContentEdits.Nodes)
	sortTimeline(item.Timeline)

	return item, nil
}

// SearchByAuthor finds PRs and issues authored by a user in a repo or org.
// GitHub's search API requires `is:pr` or `is:issue` in the query, so we query both.
func (c *Client) SearchByAuthor(owner, repo, org, author string) ([]SearchResult, error) {
	var scope string
	if org != "" {
		scope = fmt.Sprintf("org:%s", org)
	} else if owner != "" && repo != "" {
		scope = fmt.Sprintf("repo:%s/%s", owner, repo)
	} else {
		return nil, fmt.Errorf("specify -R owner/repo or --org <org> with --author")
	}

	prs, err := c.runAuthorSearch(fmt.Sprintf("%s author:%s is:pr", scope, author))
	if err != nil {
		return nil, err
	}
	issues, err := c.runAuthorSearch(fmt.Sprintf("%s author:%s is:issue", scope, author))
	if err != nil {
		return nil, err
	}
	return append(prs, issues...), nil
}

func (c *Client) runAuthorSearch(searchQuery string) ([]SearchResult, error) {

	const query = `
query($q: String!, $cursor: String) {
  search(query: $q, type: ISSUE, first: 100, after: $cursor) {
    pageInfo { hasNextPage endCursor }
    nodes {
      __typename
      ... on PullRequest {
        number
        title
        state
        url
        createdAt
        author { login }
        repository { name owner { login } }
        labels(first: 20) { nodes { name } }
      }
      ... on Issue {
        number
        title
        state
        url
        createdAt
        author { login }
        repository { name owner { login } }
        labels(first: 20) { nodes { name } }
      }
    }
  }
}`

	var results []SearchResult
	var cursor *string
	for {
		vars := map[string]any{"q": searchQuery, "cursor": cursor}
		var resp struct {
			Search struct {
				PageInfo pageInfo `json:"pageInfo"`
				Nodes    []struct {
					Typename   string    `json:"__typename"`
					Number     int       `json:"number"`
					Title      string    `json:"title"`
					State      string    `json:"state"`
					URL        string    `json:"url"`
					CreatedAt  time.Time `json:"createdAt"`
					Author     *gqlActor `json:"author"`
					Repository struct {
						Name  string `json:"name"`
						Owner struct {
							Login string `json:"login"`
						} `json:"owner"`
					} `json:"repository"`
					Labels struct {
						Nodes []struct {
							Name string `json:"name"`
						} `json:"nodes"`
					} `json:"labels"`
				} `json:"nodes"`
			} `json:"search"`
		}
		if err := c.gql.Do(query, vars, &resp); err != nil {
			return nil, fmt.Errorf("search by author: %w", err)
		}
		for _, n := range resp.Search.Nodes {
			kind := store.KindIssue
			if n.Typename == "PullRequest" {
				kind = store.KindPR
			}
			login, _ := actorLogin(n.Author)
			var labels []string
			for _, l := range n.Labels.Nodes {
				labels = append(labels, l.Name)
			}
			results = append(results, SearchResult{
				Kind:      kind,
				Owner:     n.Repository.Owner.Login,
				Repo:      n.Repository.Name,
				Number:    n.Number,
				Title:     n.Title,
				Author:    login,
				State:     n.State,
				Labels:    labels,
				CreatedAt: n.CreatedAt.Format(time.RFC3339),
				URL:       n.URL,
			})
		}
		if !resp.Search.PageInfo.HasNextPage {
			break
		}
		next := resp.Search.PageInfo.EndCursor
		cursor = &next
	}
	return results, nil
}

func (c *Client) fetchPRComments(owner, repo string, number int) ([]store.TimelineEvent, error) {
	return c.fetchComments(owner, repo, number, true)
}

func (c *Client) fetchIssueComments(owner, repo string, number int) ([]store.TimelineEvent, error) {
	return c.fetchComments(owner, repo, number, false)
}

func (c *Client) fetchComments(owner, repo string, number int, isPR bool) ([]store.TimelineEvent, error) {
	field := "issue"
	if isPR {
		field = "pullRequest"
	}
	query := fmt.Sprintf(`
query($owner: String!, $repo: String!, $number: Int!, $cursor: String) {
  repository(owner: $owner, name: $repo) {
    %s(number: $number) {
      comments(first: 100, after: $cursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          createdAt
          updatedAt
          body
          bodyHTML
          authorAssociation
          isMinimized
          minimizedReason
          author { __typename login }
          userContentEdits(first: 20) {
            nodes {
              id
              editedAt
              diff
              deletedAt
              editor { __typename login }
            }
          }
        }
      }
    }
  }
}`, field)

	type commentNode struct {
		ID                string     `json:"id"`
		CreatedAt         time.Time  `json:"createdAt"`
		UpdatedAt         *time.Time `json:"updatedAt"`
		Body              string     `json:"body"`
		BodyHTML          string     `json:"bodyHTML"`
		AuthorAssociation string     `json:"authorAssociation"`
		IsMinimized       bool       `json:"isMinimized"`
		MinimizedReason   string     `json:"minimizedReason"`
		Author            *gqlActor  `json:"author"`
		UserContentEdits  struct {
			Nodes []gqlEditNode `json:"nodes"`
		} `json:"userContentEdits"`
	}

	var events []store.TimelineEvent
	var cursor *string
	for {
		vars := map[string]any{"owner": owner, "repo": repo, "number": number, "cursor": cursor}
		var raw struct {
			Repository struct {
				PullRequest *struct {
					Comments struct {
						PageInfo pageInfo      `json:"pageInfo"`
						Nodes    []commentNode `json:"nodes"`
					} `json:"comments"`
				} `json:"pullRequest"`
				Issue *struct {
					Comments struct {
						PageInfo pageInfo      `json:"pageInfo"`
						Nodes    []commentNode `json:"nodes"`
					} `json:"comments"`
				} `json:"issue"`
			} `json:"repository"`
		}
		if err := c.gql.Do(query, vars, &raw); err != nil {
			return nil, fmt.Errorf("fetch comments: %w", err)
		}

		var nodes []commentNode
		var pi pageInfo
		if isPR && raw.Repository.PullRequest != nil {
			nodes = raw.Repository.PullRequest.Comments.Nodes
			pi = raw.Repository.PullRequest.Comments.PageInfo
		} else if !isPR && raw.Repository.Issue != nil {
			nodes = raw.Repository.Issue.Comments.Nodes
			pi = raw.Repository.Issue.Comments.PageInfo
		}

		for _, n := range nodes {
			login, actorType := actorLogin(n.Author)
			events = append(events, store.TimelineEvent{
				ID:                n.ID,
				Kind:              store.EventComment,
				CreatedAt:         n.CreatedAt,
				UpdatedAt:         n.UpdatedAt,
				Actor:             login,
				ActorType:         actorType,
				AuthorAssociation: n.AuthorAssociation,
				Body:              n.Body,
				BodyHTML:          n.BodyHTML,
				IsMinimized:       n.IsMinimized,
				MinimizedReason:   n.MinimizedReason,
			})
			events = appendEditEvents(events, fmt.Sprintf("comment by @%s", login), n.UserContentEdits.Nodes)
		}
		if !pi.HasNextPage {
			break
		}
		next := pi.EndCursor
		cursor = &next
	}
	return events, nil
}

func (c *Client) fetchPRReviews(owner, repo string, number int) ([]store.TimelineEvent, error) {
	const query = `
query($owner: String!, $repo: String!, $number: Int!, $cursor: String) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $number) {
      reviews(first: 100, after: $cursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          createdAt
          submittedAt
          state
          body
          bodyHTML
          authorAssociation
          isMinimized
          minimizedReason
          commit { oid }
          author { __typename login }
        }
      }
    }
  }
}`

	var events []store.TimelineEvent
	var cursor *string
	for {
		vars := map[string]any{"owner": owner, "repo": repo, "number": number, "cursor": cursor}
		var resp struct {
			Repository struct {
				PullRequest struct {
					Reviews struct {
						PageInfo pageInfo `json:"pageInfo"`
						Nodes    []struct {
							ID                string     `json:"id"`
							CreatedAt         time.Time  `json:"createdAt"`
							SubmittedAt       *time.Time `json:"submittedAt"`
							State             string     `json:"state"`
							Body              string     `json:"body"`
							BodyHTML          string     `json:"bodyHTML"`
							AuthorAssociation string     `json:"authorAssociation"`
							IsMinimized       bool       `json:"isMinimized"`
							MinimizedReason   string     `json:"minimizedReason"`
							Commit            *struct {
								OID string `json:"oid"`
							} `json:"commit"`
							Author *gqlActor `json:"author"`
						} `json:"nodes"`
					} `json:"reviews"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := c.gql.Do(query, vars, &resp); err != nil {
			return nil, fmt.Errorf("fetch PR reviews: %w", err)
		}
		for _, r := range resp.Repository.PullRequest.Reviews.Nodes {
			// Skip empty pending/commented wrappers if they carry no body and only wrap inline threads.
			if strings.TrimSpace(r.Body) == "" && r.State == "COMMENTED" {
				continue
			}
			ts := r.CreatedAt
			if r.SubmittedAt != nil {
				ts = *r.SubmittedAt
			}
			login, actorType := actorLogin(r.Author)
			oid := ""
			if r.Commit != nil {
				oid = r.Commit.OID
			}
			events = append(events, store.TimelineEvent{
				ID:                r.ID,
				Kind:              store.EventReview,
				CreatedAt:         ts,
				Actor:             login,
				ActorType:         actorType,
				AuthorAssociation: r.AuthorAssociation,
				Body:              r.Body,
				BodyHTML:          r.BodyHTML,
				ReviewState:       r.State,
				CommitOID:         oid,
				IsMinimized:       r.IsMinimized,
				MinimizedReason:   r.MinimizedReason,
			})
		}
		if !resp.Repository.PullRequest.Reviews.PageInfo.HasNextPage {
			break
		}
		next := resp.Repository.PullRequest.Reviews.PageInfo.EndCursor
		cursor = &next
	}
	return events, nil
}

func (c *Client) fetchPRReviewThreads(owner, repo string, number int) ([]store.TimelineEvent, error) {
	const query = `
query($owner: String!, $repo: String!, $number: Int!, $cursor: String) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $number) {
      reviewThreads(first: 50, after: $cursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          path
          line
          isOutdated
          isResolved
          comments(first: 50) {
            nodes {
              id
              createdAt
              updatedAt
              body
              bodyHTML
              diffHunk
              authorAssociation
              isMinimized
              minimizedReason
              outdated
              author { __typename login }
              userContentEdits(first: 20) {
                nodes {
                  id
                  editedAt
                  diff
                  deletedAt
                  editor { __typename login }
                }
              }
            }
          }
        }
      }
    }
  }
}`

	var events []store.TimelineEvent
	var cursor *string
	for {
		vars := map[string]any{"owner": owner, "repo": repo, "number": number, "cursor": cursor}
		var resp struct {
			Repository struct {
				PullRequest struct {
					ReviewThreads struct {
						PageInfo pageInfo `json:"pageInfo"`
						Nodes    []struct {
							ID         string `json:"id"`
							Path       string `json:"path"`
							Line       int    `json:"line"`
							IsOutdated bool   `json:"isOutdated"`
							IsResolved bool   `json:"isResolved"`
							Comments   struct {
								Nodes []struct {
									ID                string     `json:"id"`
									CreatedAt         time.Time  `json:"createdAt"`
									UpdatedAt         *time.Time `json:"updatedAt"`
									Body              string     `json:"body"`
									BodyHTML          string     `json:"bodyHTML"`
									DiffHunk          string     `json:"diffHunk"`
									AuthorAssociation string     `json:"authorAssociation"`
									IsMinimized       bool       `json:"isMinimized"`
									MinimizedReason   string     `json:"minimizedReason"`
									Outdated          bool       `json:"outdated"`
									Author            *gqlActor  `json:"author"`
									UserContentEdits  struct {
										Nodes []gqlEditNode `json:"nodes"`
									} `json:"userContentEdits"`
								} `json:"nodes"`
							} `json:"comments"`
						} `json:"nodes"`
					} `json:"reviewThreads"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := c.gql.Do(query, vars, &resp); err != nil {
			return nil, fmt.Errorf("fetch PR review threads: %w", err)
		}
		for _, th := range resp.Repository.PullRequest.ReviewThreads.Nodes {
			for _, cm := range th.Comments.Nodes {
				login, actorType := actorLogin(cm.Author)
				events = append(events, store.TimelineEvent{
					ID:                cm.ID,
					Kind:              store.EventReviewComment,
					CreatedAt:         cm.CreatedAt,
					UpdatedAt:         cm.UpdatedAt,
					Actor:             login,
					ActorType:         actorType,
					AuthorAssociation: cm.AuthorAssociation,
					Body:              cm.Body,
					BodyHTML:          cm.BodyHTML,
					IsMinimized:       cm.IsMinimized,
					MinimizedReason:   cm.MinimizedReason,
					IsOutdated:        th.IsOutdated || cm.Outdated,
					IsResolved:        th.IsResolved,
					ThreadID:          th.ID,
					Path:              th.Path,
					Line:              th.Line,
					DiffHunk:          cm.DiffHunk,
				})
				events = appendEditEvents(events, fmt.Sprintf("review comment on %s:%d by @%s", th.Path, th.Line, login), cm.UserContentEdits.Nodes)
			}
		}
		if !resp.Repository.PullRequest.ReviewThreads.PageInfo.HasNextPage {
			break
		}
		next := resp.Repository.PullRequest.ReviewThreads.PageInfo.EndCursor
		cursor = &next
	}
	return events, nil
}

func (c *Client) fetchPRTimeline(owner, repo string, number int) ([]store.TimelineEvent, []string, []store.TimelineEvent, error) {
	const query = `
query($owner: String!, $repo: String!, $number: Int!, $cursor: String) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $number) {
      timelineItems(first: 100, after: $cursor, itemTypes: [
        HEAD_REF_FORCE_PUSHED_EVENT,
        PULL_REQUEST_COMMIT,
        CLOSED_EVENT,
        REOPENED_EVENT,
        MERGED_EVENT,
        RENAMED_TITLE_EVENT,
        REVIEW_DISMISSED_EVENT
      ]) {
        pageInfo { hasNextPage endCursor }
        nodes {
          __typename
          ... on HeadRefForcePushedEvent {
            id
            createdAt
            actor { __typename login }
            beforeCommit { oid messageHeadline }
            afterCommit { oid messageHeadline }
          }
          ... on PullRequestCommit {
            id
            commit {
              oid
              messageHeadline
              committedDate
              author { name user { __typename login } }
            }
          }
          ... on ClosedEvent {
            id
            createdAt
            actor { __typename login }
          }
          ... on ReopenedEvent {
            id
            createdAt
            actor { __typename login }
          }
          ... on MergedEvent {
            id
            createdAt
            actor { __typename login }
            commit { oid }
          }
          ... on RenamedTitleEvent {
            id
            createdAt
            previousTitle
            currentTitle
            actor { __typename login }
          }
          ... on ReviewDismissedEvent {
            id
            createdAt
            dismissalMessage
            actor { __typename login }
          }
        }
      }
    }
  }
}`

	var events []store.TimelineEvent
	var commitSHAs []string
	var forcePushes []store.TimelineEvent
	var cursor *string

	for {
		vars := map[string]any{"owner": owner, "repo": repo, "number": number, "cursor": cursor}
		var resp struct {
			Repository struct {
				PullRequest struct {
					TimelineItems struct {
						PageInfo pageInfo `json:"pageInfo"`
						Nodes    []struct {
							Typename     string    `json:"__typename"`
							ID           string    `json:"id"`
							CreatedAt    time.Time `json:"createdAt"`
							Actor        *gqlActor `json:"actor"`
							BeforeCommit *struct {
								OID             string `json:"oid"`
								MessageHeadline string `json:"messageHeadline"`
							} `json:"beforeCommit"`
							AfterCommit *struct {
								OID             string `json:"oid"`
								MessageHeadline string `json:"messageHeadline"`
							} `json:"afterCommit"`
							Commit *struct {
								OID             string    `json:"oid"`
								MessageHeadline string    `json:"messageHeadline"`
								CommittedDate   time.Time `json:"committedDate"`
								Author          *struct {
									Name string    `json:"name"`
									User *gqlActor `json:"user"`
								} `json:"author"`
							} `json:"commit"`
							PreviousTitle    string `json:"previousTitle"`
							CurrentTitle     string `json:"currentTitle"`
							DismissalMessage string `json:"dismissalMessage"`
						} `json:"nodes"`
					} `json:"timelineItems"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := c.gql.Do(query, vars, &resp); err != nil {
			return nil, nil, nil, fmt.Errorf("fetch PR timeline: %w", err)
		}

		for _, n := range resp.Repository.PullRequest.TimelineItems.Nodes {
			login, actorType := actorLogin(n.Actor)
			switch n.Typename {
			case "HeadRefForcePushedEvent":
				ev := store.TimelineEvent{
					ID:        n.ID,
					Kind:      store.EventForcePush,
					CreatedAt: n.CreatedAt,
					Actor:     login,
					ActorType: actorType,
				}
				if n.BeforeCommit != nil {
					ev.BeforeCommit = n.BeforeCommit.OID
					ev.BeforeMessage = n.BeforeCommit.MessageHeadline
					commitSHAs = append(commitSHAs, n.BeforeCommit.OID)
				}
				if n.AfterCommit != nil {
					ev.AfterCommit = n.AfterCommit.OID
					ev.AfterMessage = n.AfterCommit.MessageHeadline
					commitSHAs = append(commitSHAs, n.AfterCommit.OID)
				}
				events = append(events, ev)
				forcePushes = append(forcePushes, ev)

			case "PullRequestCommit":
				if n.Commit != nil {
					cLogin := ""
					cType := ""
					if n.Commit.Author != nil {
						if n.Commit.Author.User != nil && n.Commit.Author.User.Login != "" {
							cLogin = n.Commit.Author.User.Login
							cType = n.Commit.Author.User.Typename
						} else {
							cLogin = n.Commit.Author.Name
						}
					}
					commitSHAs = append(commitSHAs, n.Commit.OID)
					events = append(events, store.TimelineEvent{
						ID:        n.ID,
						Kind:      store.EventCommit,
						CreatedAt: n.Commit.CommittedDate,
						Actor:     cLogin,
						ActorType: cType,
						CommitOID: n.Commit.OID,
						Body:      n.Commit.MessageHeadline,
					})
				}

			case "ClosedEvent":
				events = append(events, store.TimelineEvent{
					ID: n.ID, Kind: store.EventStateChange, CreatedAt: n.CreatedAt,
					Actor: login, ActorType: actorType, Action: "closed",
				})
			case "ReopenedEvent":
				events = append(events, store.TimelineEvent{
					ID: n.ID, Kind: store.EventStateChange, CreatedAt: n.CreatedAt,
					Actor: login, ActorType: actorType, Action: "reopened",
				})
			case "MergedEvent":
				oid := ""
				if n.Commit != nil {
					oid = n.Commit.OID
				}
				events = append(events, store.TimelineEvent{
					ID: n.ID, Kind: store.EventStateChange, CreatedAt: n.CreatedAt,
					Actor: login, ActorType: actorType, Action: "merged", CommitOID: oid,
				})
			case "RenamedTitleEvent":
				events = append(events, store.TimelineEvent{
					ID: n.ID, Kind: store.EventStateChange, CreatedAt: n.CreatedAt,
					Actor: login, ActorType: actorType, Action: "renamed",
					Detail: fmt.Sprintf("%q -> %q", n.PreviousTitle, n.CurrentTitle),
				})
			case "ReviewDismissedEvent":
				events = append(events, store.TimelineEvent{
					ID: n.ID, Kind: store.EventStateChange, CreatedAt: n.CreatedAt,
					Actor: login, ActorType: actorType, Action: "review_dismissed",
					Detail: n.DismissalMessage,
				})
			}
		}

		if !resp.Repository.PullRequest.TimelineItems.PageInfo.HasNextPage {
			break
		}
		next := resp.Repository.PullRequest.TimelineItems.PageInfo.EndCursor
		cursor = &next
	}

	return events, commitSHAs, forcePushes, nil
}

func (c *Client) fetchIssueTimeline(owner, repo string, number int) ([]store.TimelineEvent, error) {
	const query = `
query($owner: String!, $repo: String!, $number: Int!, $cursor: String) {
  repository(owner: $owner, name: $repo) {
    issue(number: $number) {
      timelineItems(first: 100, after: $cursor, itemTypes: [
        CLOSED_EVENT,
        REOPENED_EVENT,
        RENAMED_TITLE_EVENT
      ]) {
        pageInfo { hasNextPage endCursor }
        nodes {
          __typename
          ... on ClosedEvent { id createdAt actor { __typename login } }
          ... on ReopenedEvent { id createdAt actor { __typename login } }
          ... on RenamedTitleEvent { id createdAt previousTitle currentTitle actor { __typename login } }
        }
      }
    }
  }
}`

	var events []store.TimelineEvent
	var cursor *string
	for {
		vars := map[string]any{"owner": owner, "repo": repo, "number": number, "cursor": cursor}
		var resp struct {
			Repository struct {
				Issue struct {
					TimelineItems struct {
						PageInfo pageInfo `json:"pageInfo"`
						Nodes    []struct {
							Typename      string    `json:"__typename"`
							ID            string    `json:"id"`
							CreatedAt     time.Time `json:"createdAt"`
							Actor         *gqlActor `json:"actor"`
							PreviousTitle string    `json:"previousTitle"`
							CurrentTitle  string    `json:"currentTitle"`
						} `json:"nodes"`
					} `json:"timelineItems"`
				} `json:"issue"`
			} `json:"repository"`
		}
		if err := c.gql.Do(query, vars, &resp); err != nil {
			return nil, fmt.Errorf("fetch issue timeline: %w", err)
		}
		for _, n := range resp.Repository.Issue.TimelineItems.Nodes {
			login, actorType := actorLogin(n.Actor)
			switch n.Typename {
			case "ClosedEvent":
				events = append(events, store.TimelineEvent{
					ID: n.ID, Kind: store.EventStateChange, CreatedAt: n.CreatedAt,
					Actor: login, ActorType: actorType, Action: "closed",
				})
			case "ReopenedEvent":
				events = append(events, store.TimelineEvent{
					ID: n.ID, Kind: store.EventStateChange, CreatedAt: n.CreatedAt,
					Actor: login, ActorType: actorType, Action: "reopened",
				})
			case "RenamedTitleEvent":
				events = append(events, store.TimelineEvent{
					ID: n.ID, Kind: store.EventStateChange, CreatedAt: n.CreatedAt,
					Actor: login, ActorType: actorType, Action: "renamed",
					Detail: fmt.Sprintf("%q -> %q", n.PreviousTitle, n.CurrentTitle),
				})
			}
		}
		if !resp.Repository.Issue.TimelineItems.PageInfo.HasNextPage {
			break
		}
		next := resp.Repository.Issue.TimelineItems.PageInfo.EndCursor
		cursor = &next
	}
	return events, nil
}

func (c *Client) fetchRawAccept(apiPath, accept string) (string, error) {
	return c.fetchRESTWithHeader(apiPath, accept)
}

func (c *Client) fetchRESTWithHeader(apiPath, accept string) (string, error) {
	url := "https://api.github.com/" + strings.TrimLeft(apiPath, "/")
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "ghsp/1.0")

	httpClient := c.httpClient
	if httpClient == nil {
		httpClient = newSafeHTTPClient(30 * time.Second)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d for %s", resp.StatusCode, apiPath)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func sortTimeline(events []store.TimelineEvent) {
	sort.SliceStable(events, func(i, j int) bool {
		return events[i].CreatedAt.Before(events[j].CreatedAt)
	})
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
