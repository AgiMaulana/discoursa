package xsource

import (
	"encoding/json"
	"testing"
)

const sampleTweetDetailJSON = `{
  "data": {
    "threaded_conversation_with_injections_v2": {
      "instructions": [
        {
          "type": "TimelineAddEntries",
          "entries": [
            {
              "entryId": "tweet-100",
              "content": {
                "itemContent": {
                  "tweet_results": {
                    "result": {
                      "__typename": "Tweet",
                      "rest_id": "100",
                      "core": {
                        "user_results": {
                          "result": {
                            "rest_id": "u1",
                            "is_blue_verified": true,
                            "legacy": {
                              "screen_name": "brand",
                              "name": "Brand Official"
                            }
                          }
                        }
                      },
                      "views": {"count": "54321"},
                      "note_tweet": {
                        "note_tweet_results": {
                          "result": {
                            "text": "Full long-form launch announcement #launch #go"
                          }
                        }
                      },
                      "legacy": {
                        "full_text": "Truncated launch...",
                        "created_at": "Fri Dec 25 10:00:00 +0000 2026",
                        "favorite_count": 420,
                        "reply_count": 12,
                        "entities": {
                          "hashtags": [{"text": "launch"}, {"text": "go"}]
                        }
                      }
                    }
                  }
                }
              }
            },
            {
              "entryId": "conversationthread-200",
              "content": {
                "items": [
                  {
                    "entryId": "conversationthread-200-tweet-200",
                    "item": {
                      "itemContent": {
                        "tweet_results": {
                          "result": {
                            "__typename": "TweetWithVisibilityResults",
                            "tweet": {
                              "rest_id": "200",
                              "core": {
                                "user_results": {
                                  "result": {
                                    "rest_id": "u2",
                                    "legacy": {
                                      "screen_name": "alice",
                                      "name": "Alice"
                                    }
                                  }
                                }
                              },
                              "legacy": {
                                "full_text": "Love this release!",
                                "created_at": "Fri Dec 25 10:05:00 +0000 2026",
                                "favorite_count": 15,
                                "reply_count": 1,
                                "in_reply_to_status_id_str": "100"
                              }
                            }
                          }
                        }
                      }
                    }
                  },
                  {
                    "entryId": "conversationthread-200-tweet-201",
                    "item": {
                      "itemContent": {
                        "tweet_results": {
                          "result": {
                            "__typename": "Tweet",
                            "rest_id": "201",
                            "core": {
                              "user_results": {
                                "result": {
                                  "rest_id": "u3",
                                  "core": {
                                    "screen_name": "bob",
                                    "name": "Bob"
                                  }
                                }
                              }
                            },
                            "legacy": {
                              "full_text": "Same here!",
                              "created_at": "Fri Dec 25 10:06:00 +0000 2026",
                              "favorite_count": 3,
                              "reply_count": 0,
                              "in_reply_to_status_id_str": "200"
                            }
                          }
                        }
                      }
                    }
                  }
                ]
              }
            },
            {
              "entryId": "cursor-bottom-999",
              "content": {
                "entryType": "TimelineTimelineCursor",
                "cursorType": "Bottom",
                "value": "CURSOR_PAGE_2"
              }
            }
          ]
        }
      ]
    }
  }
}`

func TestParseTweetDetailPayload(t *testing.T) {
	var payload any
	if err := json.Unmarshal([]byte(sampleTweetDetailJSON), &payload); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	page := ParseTweetDetailPayload(payload, "100", "https://x.com/brand/status/100", "api")

	if page.PostMetadata == nil {
		t.Fatal("expected PostMetadata for root tweet")
	}
	if page.PostMetadata.Caption != "Full long-form launch announcement #launch #go" {
		t.Errorf("unexpected caption: %q", page.PostMetadata.Caption)
	}
	if page.PostMetadata.AuthorHandle != "brand" || !page.PostMetadata.AuthorVerified {
		t.Errorf("unexpected author: %+v", page.PostMetadata)
	}
	if page.PostMetadata.ViewCount == nil || *page.PostMetadata.ViewCount != 54321 {
		t.Errorf("unexpected view count: %v", page.PostMetadata.ViewCount)
	}
	if page.PostMetadata.LikeCount == nil || *page.PostMetadata.LikeCount != 420 {
		t.Errorf("unexpected like count: %v", page.PostMetadata.LikeCount)
	}
	if len(page.PostMetadata.Hashtags) != 2 {
		t.Errorf("expected 2 hashtags, got %v", page.PostMetadata.Hashtags)
	}
	if page.TotalCount == nil || *page.TotalCount != 12 {
		t.Errorf("unexpected TotalCount: %v", page.TotalCount)
	}

	if len(page.Comments) != 2 {
		t.Fatalf("expected 2 comments, got %d", len(page.Comments))
	}
	c0 := page.Comments[0]
	if c0.ID != "200" || c0.Username != "alice" || c0.IsReply || c0.ParentID != "" {
		t.Errorf("unexpected direct reply: %+v", c0)
	}
	c1 := page.Comments[1]
	if c1.ID != "201" || c1.Username != "bob" || !c1.IsReply || c1.ParentID != "200" {
		t.Errorf("unexpected nested reply: %+v", c1)
	}

	if !page.HasNextPage || page.NextCursor != "CURSOR_PAGE_2" {
		t.Errorf("unexpected cursor: hasNext=%v cursor=%q", page.HasNextPage, page.NextCursor)
	}
}
