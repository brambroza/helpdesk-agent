// Zabbix webhook script for the "GO Along NOC" media type.
// Same code is embedded in goalong_noc_mediatype.yaml; this copy is for review and tests.
// Sends one JSON object per problem / recovery to the NOC ingest endpoint.
var GoAlongNOC = {
    severityMap: { '5': 'critical', '4': 'high', '3': 'average', '2': 'warning', '1': 'info', '0': 'info' },

    build: function (p) {
        var tags = [];
        try { tags = JSON.parse(p.event_tags || '[]'); } catch (e) { tags = []; }
        var tenant = '';
        for (var i = 0; i < tags.length; i++) {
            if (tags[i].tag === 'tenant') { tenant = tags[i].value; }
        }
        return {
            source: 'zabbix',
            event_id: p.event_id,
            status: p.event_value === '0' ? 'resolved' : 'problem',
            severity: GoAlongNOC.severityMap[p.event_nseverity] || 'info',
            tenant_id: tenant,
            host: p.host_name,
            host_ip: p.host_ip,
            problem: p.event_name,
            started_at: p.event_date + ' ' + p.event_time,
            tags: tags
        };
    },

    send: function (p, payload) {
        var req = new HttpRequest();
        req.addHeader('Content-Type: application/json');
        req.addHeader('Authorization: Bearer ' + p.token);
        var resp = req.post(p.url, JSON.stringify(payload));
        var status = req.getStatus();
        if (status < 200 || status >= 300) {
            throw 'GO Along NOC: HTTP ' + status + ': ' + resp;
        }
        return 'OK';
    }
};

try {
    var params = JSON.parse(value);
    if (!params.url || !params.token) { throw 'url and token parameters are required'; }
    var payload = GoAlongNOC.build(params);
    if (!payload.tenant_id) { Zabbix.log(3, '[GO Along NOC] host ' + payload.host + ' has no tenant tag'); }
    return GoAlongNOC.send(params, payload);
} catch (error) {
    Zabbix.log(3, '[GO Along NOC] ' + error);
    throw 'Sending failed: ' + error;
}
