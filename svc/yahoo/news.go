// Fetches Yahoo Finance's ticker news GraphQL endpoint and converts its
// lightyearList edges to the stable model.NewsItem surface.
package yahoo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/bizshuk/yfin/model"
)

const (
	newsDefaultCount = 10
	newsListSlug     = "list=finance-US-en-US-ticker-news"
	newsGraphQLQuery = `
query FinanceTickerListNews($listInput: LightyearListInput!, $clientContext: ClientContext!, $mlRecsInput: MLRecsInput!, $gqlContext: [GqlContext] = [], $imageResize: [ImageResizeInput!]! = [], $mlRecsFirst: Int, $after: String) {
  lightyearList: financeTickerList(list_input: $listInput, cc: $clientContext) {
    main: mlRecsStream(mlRecsInput: $mlRecsInput, first: $mlRecsFirst, after: $after) {
      edges { node { asset(gqlContext: $gqlContext) {
        __typename
        ... on Story { id: uuid title previewUrl(cc: $clientContext) isPremiumNews contentAttributes { ...Attrs } finance { ...Tickers } }
        ... on Video { id: uuid title previewUrl(cc: $clientContext) contentAttributes { ...Attrs } finance { ...Tickers } }
        ... on Outlink { id: uuid title: headline description displayTime url provider { displayName url } contentAttributes { thumbnail { ...Image } } }
      } } }
      pageInfo { hasNextPage endCursor }
    }
  }
}
fragment Image on Image { url height width resized(resizeInput: $imageResize) { url height width transformLabel } }
fragment Attrs on ContentAttributes {
  description summary publishTime displayTime isHosted canonicalUrl clickthroughUrl(cc: $clientContext)
  provider { displayName url } thumbnail { ...Image }
}
fragment Tickers on Finance { stockTickers { symbol } }
`
)

type newsGraphQLRequest struct {
	OperationName string                 `json:"operationName"`
	Query         string                 `json:"query"`
	Variables     newsGraphQLVariables   `json:"variables"`
}

type newsGraphQLVariables struct {
	ClientContext newsClientContext      `json:"clientContext"`
	GqlContext    []newsGqlContext       `json:"gqlContext"`
	ImageResize   []newsImageResize      `json:"imageResize"`
	ListInput     newsListInput          `json:"listInput"`
	MLRecsInput   newsMLRecsInput        `json:"mlRecsInput"`
	MLRecsFirst   int                    `json:"mlRecsFirst"`
	After         *string                `json:"after"`
}

type newsClientContext struct {
	Device string `json:"device"`
	Lang   string `json:"lang"`
	Region string `json:"region"`
	Site   string `json:"site"`
}

type newsGqlContext struct {
	ListAlias string `json:"listAlias"`
}

type newsImageResize struct {
	Operations     []string `json:"operations"`
	TransformLabel string   `json:"transformLabel"`
}

type newsListInput struct {
	DisableDedupe               bool                `json:"disableDedupe"`
	EnableBlockedContent        bool                `json:"enableBlockedContent"`
	EnableQueryTimeLicenseCheck bool                `json:"enableQueryTimeLicenseCheck"`
	FilterClientContext         bool                `json:"filterClientContext"`
	GetFullList                 bool                `json:"getFullList"`
	QueryVariables              newsQueryVariables  `json:"queryVariables"`
	Slug                        string              `json:"slug"`
}

type newsQueryVariables struct {
	TickerSymbol []string `json:"tickerSymbol"`
}

type newsMLRecsInput struct {
	Count     int           `json:"count"`
	Instance  string        `json:"instance"`
	RankInput newsRankInput `json:"rankInput"`
}

type newsRankInput struct {
	FinanceQuoteNewsV2 newsRankParams `json:"financeQuoteNewsV2"`
}

type newsRankParams struct {
	AboutnessWeight    float64  `json:"aboutnessWeight"`
	BoostDurationHours int      `json:"boostDurationHours"`
	HalfLifeHours      int      `json:"halfLifeHours"`
	RecencyWeight      float64  `json:"recencyWeight"`
	TickerSymbol       []string `json:"tickerSymbol"`
}

type newsEnvelope struct {
	Data struct {
		LightyearList struct {
			Main struct {
				Edges []struct {
					Node struct {
						Asset *newsAsset `json:"asset"`
					} `json:"node"`
				} `json:"edges"`
			} `json:"main"`
		} `json:"lightyearList"`
	} `json:"data"`
}

type newsProvider struct {
	DisplayName string `json:"displayName"`
	URL         string `json:"url"`
}

type newsAsset struct {
	TypeName          string        `json:"__typename"`
	Title             string        `json:"title"`
	Description       string        `json:"description"`
	DisplayTime       string        `json:"displayTime"`
	URL               string        `json:"url"`
	Provider          *newsProvider `json:"provider"`
	ContentAttributes *struct {
		Description     string        `json:"description"`
		Summary         string        `json:"summary"`
		PublishTime     string        `json:"publishTime"`
		DisplayTime     string        `json:"displayTime"`
		CanonicalURL    string        `json:"canonicalUrl"`
		ClickthroughURL string        `json:"clickthroughUrl"`
		Provider        *newsProvider `json:"provider"`
	} `json:"contentAttributes"`
}

// FetchNews fetches the latest ten ticker news items from Yahoo Finance.
func (c *Client) FetchNews(ctx context.Context, symbol string) ([]model.NewsItem, error) {
	payload := newsGraphQLRequest{
		OperationName: "FinanceTickerListNews",
		Query:         newsGraphQLQuery,
		Variables: newsGraphQLVariables{
			ClientContext: newsClientContext{
				Device: "desktop",
				Lang:   "en-US",
				Region: "US",
				Site:   "finance",
			},
			GqlContext: []newsGqlContext{{ListAlias: newsListSlug}},
			ImageResize: []newsImageResize{{
				Operations:     []string{"resizefill_w170_h128"},
				TransformLabel: "170x128",
			}},
			ListInput: newsListInput{
				EnableQueryTimeLicenseCheck: true,
				GetFullList:                 true,
				QueryVariables:              newsQueryVariables{TickerSymbol: []string{symbol}},
				Slug:                        newsListSlug,
			},
			MLRecsInput: newsMLRecsInput{
				Count:    200,
				Instance: "FINANCE",
				RankInput: newsRankInput{
					FinanceQuoteNewsV2: newsRankParams{
						AboutnessWeight:    0,
						BoostDurationHours: 16,
						HalfLifeHours:      24,
						RecencyWeight:      1,
						TickerSymbol:       []string{symbol},
					},
				},
			},
			MLRecsFirst: newsDefaultCount,
			After:       nil,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode news request: %w", err)
	}

	endpoint := strings.TrimRight(c.newsBaseURL, "/") + "/"
	ctx = circuitContext(ctx, circuitGroupNews)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create news request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-yahoo-cg-client-name", "finance")

	resp, err := c.httpClient.Do(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("fetch news: %w", err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read news response: %w", err)
	}
	return decodeNews(responseBody, symbol)
}

func decodeNews(data []byte, symbol string) ([]model.NewsItem, error) {
	var envelope newsEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("decode news response: %w", err)
	}

	edges := envelope.Data.LightyearList.Main.Edges
	items := make([]model.NewsItem, 0, len(edges))
	for _, edge := range edges {
		item, ok := parseNewsAsset(edge.Node.Asset, symbol)
		if !ok {
			continue
		}
		items = append(items, item)
	}
	return items, nil
}

func parseNewsAsset(asset *newsAsset, symbol string) (model.NewsItem, bool) {
	if asset == nil {
		return model.NewsItem{}, false
	}

	var title, articleURL, source, summary, pubDateRaw string
	switch asset.TypeName {
	case "Story", "Video":
		title = strings.TrimSpace(asset.Title)
		if attrs := asset.ContentAttributes; attrs != nil {
			articleURL = strings.TrimSpace(attrs.CanonicalURL)
			if articleURL == "" {
				articleURL = strings.TrimSpace(attrs.ClickthroughURL)
			}
			if attrs.Provider != nil {
				source = strings.TrimSpace(attrs.Provider.DisplayName)
			}
			summary = strings.TrimSpace(attrs.Summary)
			if summary == "" {
				summary = strings.TrimSpace(attrs.Description)
			}
			pubDateRaw = attrs.PublishTime
			if pubDateRaw == "" {
				pubDateRaw = attrs.DisplayTime
			}
		}
	case "Outlink":
		title = strings.TrimSpace(asset.Title)
		articleURL = strings.TrimSpace(asset.URL)
		if asset.Provider != nil {
			source = strings.TrimSpace(asset.Provider.DisplayName)
		}
		summary = strings.TrimSpace(asset.Description)
		pubDateRaw = asset.DisplayTime
	default:
		return model.NewsItem{}, false
	}

	if title == "" || articleURL == "" {
		return model.NewsItem{}, false
	}
	publishedAt, _ := time.Parse(time.RFC3339, pubDateRaw)
	return model.NewsItem{
		Title:       title,
		URL:         articleURL,
		Source:      source,
		Summary:     summary,
		PublishedAt: publishedAt,
		Symbols:     []string{symbol},
	}, true
}
