# Adding a new domain

Worked example: adding a `posts` feature with create/read endpoints.

## 1. Migration

```bash
make migrate-create NAME=create_posts
```

Edit the generated up file:

```sql
-- db/migrations/005_create_posts.up.sql
CREATE TABLE posts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(200) NOT NULL,
    body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_posts_user_id ON posts(user_id);
CREATE TRIGGER trigger_posts_updated_at BEFORE UPDATE ON posts
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
```

And the down file:

```sql
-- db/migrations/005_create_posts.down.sql
DROP TABLE IF EXISTS posts;
```

Apply: `make migrate-up`.

## 2. Queries

```sql
-- db/queries/posts.sql
-- name: CreatePost :one
INSERT INTO posts (user_id, title, body) VALUES ($1, $2, $3) RETURNING *;

-- name: GetPostByID :one
SELECT * FROM posts WHERE id = $1;

-- name: ListPostsByUser :many
SELECT * FROM posts WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3;
```

Generate Go code: `make sqlc-gen`. New types and methods now exist in `internal/db/`.

## 3. Domain entity

```go
// internal/domain/post.go
package domain

import (
    "time"
    "github.com/google/uuid"
)

type Post struct {
    ID        uuid.UUID `json:"id"`
    UserID    uuid.UUID `json:"user_id"`
    Title     string    `json:"title"`
    Body      string    `json:"body"`
    CreatedAt time.Time `json:"created_at"`
    UpdatedAt time.Time `json:"updated_at"`
}
```

Add a `ErrPostNotFound` to `internal/domain/errors.go`.

## 4. Mapper

Add to `internal/mapper/mapper.go`:

```go
func DBPostToDomain(p *db.Post) *domain.Post {
    if p == nil { return nil }
    return &domain.Post{
        ID:        p.ID,
        UserID:    p.UserID,
        Title:     p.Title,
        Body:      p.Body,
        CreatedAt: p.CreatedAt,
        UpdatedAt: p.UpdatedAt,
    }
}
```

## 5. DTOs

```go
// internal/dto/posts_requests.go
package dto

type CreatePostRequest struct {
    Title string `json:"title" binding:"required,min=1,max=200"`
    Body  string `json:"body"  binding:"required,min=1"`
}
```

```go
// internal/dto/posts_responses.go
package dto

import (
    "time"
    "github.com/FactualTechAthereusUS/<your-product>/internal/domain"
)

type PostResponse struct {
    ID        string    `json:"id"`
    UserID    string    `json:"user_id"`
    Title     string    `json:"title"`
    Body      string    `json:"body"`
    CreatedAt time.Time `json:"created_at"`
    UpdatedAt time.Time `json:"updated_at"`
}

func NewPostResponse(p *domain.Post) PostResponse {
    return PostResponse{
        ID:        p.ID.String(),
        UserID:    p.UserID.String(),
        Title:     p.Title,
        Body:      p.Body,
        CreatedAt: p.CreatedAt,
        UpdatedAt: p.UpdatedAt,
    }
}
```

Add `ErrCodePostNotFound = "POST_NOT_FOUND"` to `internal/dto/response.go`.

## 6. Repository

```go
// internal/posts/repository.go
package posts

import (
    "context"
    "errors"

    "github.com/FactualTechAthereusUS/<your-product>/internal/domain"
    "github.com/FactualTechAthereusUS/<your-product>/internal/mapper"
    db "github.com/FactualTechAthereusUS/<your-product>/internal/db"

    "github.com/google/uuid"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
    Create(ctx context.Context, userID uuid.UUID, title, body string) (*domain.Post, error)
    GetByID(ctx context.Context, id uuid.UUID) (*domain.Post, error)
    ListByUser(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]*domain.Post, error)
}

type repository struct{ q *db.Queries }

func NewRepository(pool *pgxpool.Pool) Repository {
    return &repository{q: db.New(pool)}
}

func (r *repository) Create(ctx context.Context, userID uuid.UUID, title, body string) (*domain.Post, error) {
    p, err := r.q.CreatePost(ctx, db.CreatePostParams{UserID: userID, Title: title, Body: body})
    if err != nil { return nil, err }
    return mapper.DBPostToDomain(p), nil
}

func (r *repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Post, error) {
    p, err := r.q.GetPostByID(ctx, id)
    if err != nil {
        if errors.Is(err, pgx.ErrNoRows) { return nil, domain.ErrPostNotFound }
        return nil, err
    }
    return mapper.DBPostToDomain(p), nil
}

func (r *repository) ListByUser(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]*domain.Post, error) {
    rows, err := r.q.ListPostsByUser(ctx, db.ListPostsByUserParams{UserID: userID, Limit: limit, Offset: offset})
    if err != nil { return nil, err }
    out := make([]*domain.Post, 0, len(rows))
    for _, p := range rows { out = append(out, mapper.DBPostToDomain(p)) }
    return out, nil
}
```

## 7. Service

```go
// internal/posts/service.go
package posts

import (
    "context"
    "github.com/FactualTechAthereusUS/<your-product>/internal/domain"
    "github.com/google/uuid"
)

type Service interface {
    Create(ctx context.Context, userID uuid.UUID, title, body string) (*domain.Post, error)
    Get(ctx context.Context, id uuid.UUID) (*domain.Post, error)
    ListMine(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]*domain.Post, error)
}

type service struct{ repo Repository }

func NewService(repo Repository) Service { return &service{repo: repo} }

func (s *service) Create(ctx context.Context, userID uuid.UUID, title, body string) (*domain.Post, error) {
    return s.repo.Create(ctx, userID, title, body)
}
func (s *service) Get(ctx context.Context, id uuid.UUID) (*domain.Post, error) {
    return s.repo.GetByID(ctx, id)
}
func (s *service) ListMine(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]*domain.Post, error) {
    return s.repo.ListByUser(ctx, userID, limit, offset)
}
```

## 8. Handler

```go
// internal/posts/handler.go
package posts

import (
    "errors"
    "net/http"

    "github.com/FactualTechAthereusUS/<your-product>/internal/domain"
    "github.com/FactualTechAthereusUS/<your-product>/internal/dto"
    "github.com/FactualTechAthereusUS/<your-product>/internal/middleware"

    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
)

type Handler struct{ service Service }

func NewHandler(s Service) *Handler { return &Handler{service: s} }

func (h *Handler) Create(c *gin.Context) {
    var req dto.CreatePostRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
        return
    }
    userID := middleware.MustParseUserID(c)
    post, err := h.service.Create(c.Request.Context(), userID, req.Title, req.Body)
    if err != nil { h.handleErr(c, err); return }
    c.JSON(http.StatusCreated, dto.NewSuccessResponse(http.StatusCreated, "Post created", dto.NewPostResponse(post)))
}

func (h *Handler) Get(c *gin.Context) {
    id, err := uuid.Parse(c.Param("id"))
    if err != nil {
        c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid id", dto.ErrCodeValidation, err.Error()))
        return
    }
    post, err := h.service.Get(c.Request.Context(), id)
    if err != nil { h.handleErr(c, err); return }
    c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "Post retrieved", dto.NewPostResponse(post)))
}

func (h *Handler) handleErr(c *gin.Context, err error) {
    switch {
    case errors.Is(err, domain.ErrPostNotFound):
        c.JSON(http.StatusNotFound, dto.NewErrorResponse(http.StatusNotFound, "Post not found", dto.ErrCodePostNotFound, err.Error()))
    default:
        c.JSON(http.StatusInternalServerError, dto.NewErrorResponse(http.StatusInternalServerError, "Internal error", dto.ErrCodeInternalError, err.Error()))
    }
}
```

## 9. Wire into the container

In `internal/container/container.go`:

```go
import "github.com/FactualTechAthereusUS/<your-product>/internal/posts"

type Container struct {
    // ...
    PostsRepo    posts.Repository
    PostsService posts.Service
}

func (c *Container) initRepositories() {
    // ... existing
    c.PostsRepo = posts.NewRepository(c.Pool)
}

func (c *Container) initServices() error {
    // ... existing
    c.PostsService = posts.NewService(c.PostsRepo)
    return nil
}
```

## 10. Routes

In `api/routes/v1.go`:

```go
import "github.com/FactualTechAthereusUS/<your-product>/internal/posts"

type V1Services struct {
    // ...
    Posts posts.Service
}

func RegisterV1Routes(router *gin.Engine, services V1Services) {
    // ...
    postsHandler := posts.NewHandler(services.Posts)

    postsGroup := v1.Group("/posts")
    postsGroup.Use(middleware.AuthMiddleware(services.Auth))
    {
        postsGroup.POST("", postsHandler.Create)
        postsGroup.GET("/:id", postsHandler.Get)
    }
}
```

In `internal/server/server.go`, pass `c.PostsService` to `routes.RegisterV1Routes`.

## 11. Tech-doc

Create `tech-docs/posts/POSTS_API_CONTRACT.md` following the structure in `auth/AUTH_API_CONTRACT.md`. Without this, frontend agents will guess.

## 12. Test it

```bash
make sqlc-gen
make run
curl -X POST http://localhost:8080/api/v1/posts \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"title":"hello","body":"world"}'
```
