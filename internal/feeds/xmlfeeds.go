package feeds

import (
	"encoding/xml"
	"io"
	"time"
)

// RSS writes an RSS 2.0 feed: RFC 822 dates, a guid and a link per event.
func RSS(w io.Writer, in Input) error {
	type guid struct {
		IsPermaLink string `xml:"isPermaLink,attr"`
		Value       string `xml:",chardata"`
	}
	type item struct {
		Title       string `xml:"title"`
		Link        string `xml:"link"`
		GUID        guid   `xml:"guid"`
		PubDate     string `xml:"pubDate,omitempty"`
		Description string `xml:"description"`
	}
	type atomLink struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
		Type string `xml:"type,attr"`
	}
	type channel struct {
		Title         string   `xml:"title"`
		Link          string   `xml:"link"`
		Description   string   `xml:"description"`
		Language      string   `xml:"language"`
		LastBuildDate string   `xml:"lastBuildDate"`
		Self          atomLink `xml:"atom:link"`
		Items         []item   `xml:"item"`
	}
	type rss struct {
		XMLName xml.Name `xml:"rss"`
		Version string   `xml:"version,attr"`
		Atom    string   `xml:"xmlns:atom,attr"`
		Channel channel  `xml:"channel"`
	}
	loc := in.Location.Loc()
	doc := rss{Version: "2.0", Atom: "http://www.w3.org/2005/Atom", Channel: channel{
		Title: in.Title(), Link: in.LocationURL(), Description: in.Location.Description,
		Language: "en-us", LastBuildDate: in.Updated.UTC().Format(time.RFC1123Z),
		Self: atomLink{Href: in.FeedURL("rss"), Rel: "self", Type: "application/rss+xml"},
	}}
	for _, e := range in.Listing.All() {
		it := item{Title: EntryTitle(e), Link: in.EventURL(e),
			GUID:        guid{IsPermaLink: "false", Value: e.ID + "@" + UIDDomain},
			Description: Summary(e, loc)}
		if e.PublishedAt != nil {
			it.PubDate = e.PublishedAt.UTC().Format(time.RFC1123Z)
		}
		doc.Channel.Items = append(doc.Channel.Items, it)
	}
	return writeXML(w, doc)
}

// Atom writes an Atom 1.0 feed with tag: URIs and RFC 3339 timestamps.
func Atom(w io.Writer, in Input) error {
	type link struct {
		Rel  string `xml:"rel,attr"`
		Type string `xml:"type,attr,omitempty"`
		Href string `xml:"href,attr"`
	}
	type author struct {
		Name string `xml:"name"`
		URI  string `xml:"uri"`
	}
	type entry struct {
		Title     string `xml:"title"`
		ID        string `xml:"id"`
		Link      link   `xml:"link"`
		Published string `xml:"published,omitempty"`
		Updated   string `xml:"updated"`
		Summary   string `xml:"summary"`
	}
	type feed struct {
		XMLName  xml.Name `xml:"http://www.w3.org/2005/Atom feed"`
		Title    string   `xml:"title"`
		Subtitle string   `xml:"subtitle,omitempty"`
		ID       string   `xml:"id"`
		Links    []link   `xml:"link"`
		Updated  string   `xml:"updated"`
		Author   author   `xml:"author"`
		Entries  []entry  `xml:"entry"`
	}
	loc := in.Location.Loc()
	f := feed{
		Title: in.Title(), Subtitle: in.Location.Description,
		ID: "tag:" + UIDDomain + "," + tagDate + ":" + in.Location.Slug,
		Links: []link{
			{Rel: "alternate", Type: "text/html", Href: in.LocationURL()},
			{Rel: "self", Type: "application/atom+xml", Href: in.FeedURL("atom")},
		},
		Updated: in.Updated.UTC().Format(time.RFC3339),
		Author:  author{Name: in.Location.Name, URI: in.LocationURL()},
	}
	for _, e := range in.Listing.All() {
		en := entry{Title: EntryTitle(e),
			ID:      "tag:" + UIDDomain + "," + tagDate + ":" + in.Location.Slug + "/event/" + e.ID,
			Link:    link{Rel: "alternate", Type: "text/html", Href: in.EventURL(e)},
			Updated: e.UpdatedAt.UTC().Format(time.RFC3339),
			Summary: Summary(e, loc)}
		if e.PublishedAt != nil {
			en.Published = e.PublishedAt.UTC().Format(time.RFC3339)
		}
		f.Entries = append(f.Entries, en)
	}
	return writeXML(w, f)
}

func writeXML(w io.Writer, v any) error {
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}
