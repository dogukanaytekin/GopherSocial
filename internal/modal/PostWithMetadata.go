package modal

type PostWithMetadata struct {
	Post
	CommentCount int64 `json:"comment_count"`
}
