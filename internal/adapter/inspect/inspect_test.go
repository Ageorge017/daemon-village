package inspect

import (
	"fmt"
	"strings"
	"testing"

	"daemon-village/internal/model"
)

func TestLinks(t *testing.T) {
	const form = `{"State":{"Status":"running"},"HostConfig":{"Memory":0,"NetworkMode":%s},"Config":{"Env":["PASSWORD=secret"],
		"Labels":{"com.docker.compose.project":"media","com.docker.compose.service":"sab","com.docker.compose.depends_on":%s,"traefik.secret":"secret","daemonvillage.home":"pond"}}}`
	for _, c := range [][4]string{
		{`"container:0123456789ab"`, `"vpn:service_started:false,db:service_healthy:true"`, "0123456789ab", "vpn db"},
		{`"media_secret"`, `""`, "", ""},
		{`"host"`, `null`, "", ""},
		{`5`, `""`, "", ""},
	} {
		d, err := Parse([]byte(fmt.Sprintf(form, c[0], c[1])))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(fmt.Sprintf("%+v", d), "secret") {
			t.Errorf("kept something private: %+v", d)
		}
		var o model.Observation
		d.Describe(&o)
		if o.NetworkOf != c[2] || strings.Join(o.StartsAfter, " ") != c[3] || o.Project != "media" || o.Service != "sab" || len(o.Labels) != 1 {
			t.Errorf("%s: %+v", c[0], o)
		}
	}
	if d, err := Parse([]byte(`{"State":{"Status":"running"},"Config":{"Labels":null}}`)); err != nil || d.Compose.Project != "" {
		t.Errorf("without labels: %+v %v", d, err)
	}
}
