package cast

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// avTransport is the UPnP service a TV plays a stream with.
const avTransport = "urn:schemas-upnp-org:service:AVTransport:1"

// description is the part of a UPnP device description a TV is found by: its name, its maker,
// and where its AVTransport service answers. A TV may list it on an embedded device.
type description struct {
	Device device `xml:"device"`
}

type device struct {
	UDN          string    `xml:"UDN"`
	FriendlyName string    `xml:"friendlyName"`
	Manufacturer string    `xml:"manufacturer"`
	ModelName    string    `xml:"modelName"`
	Services     []service `xml:"serviceList>service"`
	Devices      []device  `xml:"deviceList>device"`
}

type service struct {
	Type    string `xml:"serviceType"`
	Control string `xml:"controlURL"`
}

// transport is the device, itself or embedded, whose AVTransport service has a control URL.
func (d device) transport() (device, string, bool) {
	for _, s := range d.Services {
		if strings.HasPrefix(s.Type, "urn:schemas-upnp-org:service:AVTransport:") && s.Control != "" {
			return d, s.Control, true
		}
	}
	for _, e := range d.Devices {
		if t, c, ok := e.transport(); ok {
			return t, c, true
		}
	}
	return device{}, "", false
}

// describe reads the description at location: the TV, if it plays streams.
func describe(ctx context.Context, client *http.Client, location string) (TV, error) {
	loc, err := url.Parse(location)
	if err != nil || (loc.Scheme != "http" && loc.Scheme != "https") || loc.Host == "" {
		return TV{}, fmt.Errorf("cast: no such place: %q", location)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		return TV{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return TV{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return TV{}, fmt.Errorf("cast: %s: %s", location, res.Status)
	}
	var d description
	if err := xml.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&d); err != nil {
		return TV{}, fmt.Errorf("cast: %s: %w", location, err)
	}
	dev, control, ok := d.Device.transport()
	if !ok {
		return TV{}, fmt.Errorf("cast: %s plays nothing", location)
	}
	ctl, err := loc.Parse(control)
	if err != nil {
		return TV{}, err
	}
	name := strings.TrimSpace(dev.FriendlyName)
	if name == "" {
		name = strings.TrimSpace(d.Device.FriendlyName)
	}
	if name == "" {
		name = "A TV"
	}
	id := idOf(cmpOr(dev.UDN, d.Device.UDN, location))
	return TV{ID: id, Name: name, Maker: strings.TrimSpace(cmpOr(dev.Manufacturer, d.Device.Manufacturer)),
		Model: strings.TrimSpace(cmpOr(dev.ModelName, d.Device.ModelName)), control: ctl.String(), host: ctl.Hostname()}, nil
}

// idOf is a TV's id as a page can carry it: its UDN's letters, digits and dashes.
func idOf(udn string) string {
	udn = strings.TrimPrefix(strings.TrimSpace(udn), "uuid:")
	var b strings.Builder
	for _, r := range udn {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			b.WriteRune(r)
		}
		if b.Len() == 64 {
			break
		}
	}
	return b.String()
}

func cmpOr(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// soapFault is what a TV says when it won't do an action.
type soapFault struct {
	Code        string `xml:"Body>Fault>detail>UPnPError>errorCode"`
	Description string `xml:"Body>Fault>detail>UPnPError>errorDescription"`
}

// act asks the TV's AVTransport to do action with args (in order), and returns its answer's body.
func act(ctx context.Context, client *http.Client, control, action string, args ...[2]string) ([]byte, error) {
	var body bytes.Buffer
	body.WriteString(`<?xml version="1.0" encoding="utf-8"?>` +
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>`)
	fmt.Fprintf(&body, `<u:%s xmlns:u="%s"><InstanceID>0</InstanceID>`, action, avTransport)
	for _, a := range args {
		fmt.Fprintf(&body, "<%s>", a[0])
		xml.EscapeText(&body, []byte(a[1]))
		fmt.Fprintf(&body, "</%s>", a[0])
	}
	fmt.Fprintf(&body, `</u:%s></s:Body></s:Envelope>`, action)
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, control, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+avTransport+"#"+action+`"`)
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cast: the TV didn't answer: %w", err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		var f soapFault
		if xml.Unmarshal(out, &f) == nil && f.Code != "" {
			return nil, fmt.Errorf("cast: the TV won't %s: %s %s", action, f.Code, f.Description)
		}
		return nil, fmt.Errorf("cast: the TV won't %s: %s", action, res.Status)
	}
	return out, nil
}

// didl is the description a TV shows for what it's sent: its title, and how it's served.
func didl(title, link, mime string, seekable bool) string {
	flags := features(seekable)
	var b bytes.Buffer
	b.WriteString(`<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/">`)
	b.WriteString(`<item id="0" parentID="-1" restricted="1"><dc:title>`)
	xml.EscapeText(&b, []byte(title))
	b.WriteString(`</dc:title><upnp:class>object.item.videoItem</upnp:class><res protocolInfo="`)
	xml.EscapeText(&b, []byte("http-get:*:"+mime+":"+flags))
	b.WriteString(`">`)
	xml.EscapeText(&b, []byte(link))
	b.WriteString(`</res></item></DIDL-Lite>`)
	return b.String()
}

// clock is a duration as UPnP writes it, H:MM:SS.
func clock(s int) string {
	if s < 0 {
		s = 0
	}
	return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
}

// seconds reads UPnP's H:MM:SS (with or without a fraction); NOT_IMPLEMENTED and the like are 0.
func seconds(c string) int {
	c, _, _ = strings.Cut(strings.TrimSpace(c), ".")
	parts := strings.Split(c, ":")
	if len(parts) != 3 {
		return 0
	}
	total := 0
	for _, p := range parts {
		n := 0
		for _, r := range p {
			if r < '0' || r > '9' {
				return 0
			}
			n = n*10 + int(r-'0')
		}
		total = total*60 + n
	}
	return total
}
