enum TailscaleAction { status, configure, login, logout }

class TailscaleSettings {
  const TailscaleSettings({
    this.enabled = false,
    this.hostname = '',
    this.controlUrl = '',
    this.acceptRoutes = false,
    this.exitNode = '',
  });

  factory TailscaleSettings.fromJson(Map<String, dynamic> json) {
    return TailscaleSettings(
      enabled: json['enabled'] == true,
      hostname: json['hostname'] as String? ?? '',
      controlUrl: json['controlUrl'] as String? ?? '',
      acceptRoutes: json['acceptRoutes'] == true,
      exitNode: json['exitNode'] as String? ?? '',
    );
  }

  final bool enabled;
  final String hostname;
  final String controlUrl;
  final bool acceptRoutes;
  final String exitNode;

  TailscaleSettings copyWith({
    bool? enabled,
    String? hostname,
    String? controlUrl,
    bool? acceptRoutes,
    String? exitNode,
  }) {
    return TailscaleSettings(
      enabled: enabled ?? this.enabled,
      hostname: hostname ?? this.hostname,
      controlUrl: controlUrl ?? this.controlUrl,
      acceptRoutes: acceptRoutes ?? this.acceptRoutes,
      exitNode: exitNode ?? this.exitNode,
    );
  }

  Map<String, Object> toJson() => {
    'enabled': enabled,
    'hostname': hostname,
    'controlUrl': controlUrl,
    'acceptRoutes': acceptRoutes,
    'exitNode': exitNode,
  };
}

class TailscalePeer {
  TailscalePeer.fromJson(Map<String, dynamic> json)
    : name = json['name'] as String,
      dnsName = json['dnsName'] as String,
      ips = (json['ips'] as List<dynamic>?)?.cast<String>() ?? const [],
      online = json['online'] == true,
      exitNode = json['exitNode'] == true;

  final String name;
  final String dnsName;
  final List<String> ips;
  final bool online;
  final bool exitNode;
}

class TailscaleStatus {
  TailscaleStatus.fromJson(Map<String, dynamic> json)
    : settings = TailscaleSettings.fromJson(
        Map<String, dynamic>.from(json['settings'] as Map),
      ),
      state = json['state'] as String,
      defaultHostname = json['defaultHostname'] as String? ?? 'harmonylink',
      machineName = json['machineName'] as String? ?? '',
      authUrl = Uri.tryParse(json['authUrl'] as String? ?? ''),
      ips = (json['ips'] as List<dynamic>?)?.cast<String>() ?? const [],
      magicDns = json['magicDns'] as String? ?? '',
      exitNodeActive = json['exitNodeActive'] == true,
      peers = [
        for (final peer in json['peers'] as List<dynamic>? ?? const [])
          TailscalePeer.fromJson(Map<String, dynamic>.from(peer as Map)),
      ];

  final TailscaleSettings settings;
  final String state;
  final String defaultHostname;
  final String machineName;
  final Uri? authUrl;
  final List<String> ips;
  final String magicDns;
  final bool exitNodeActive;
  final List<TailscalePeer> peers;

  String get configuredHostname =>
      settings.hostname.isEmpty ? defaultHostname : settings.hostname;

  Uri? get browserLogin {
    final url = authUrl;
    return url != null &&
            url.scheme == 'https' &&
            url.host.isNotEmpty &&
            url.userInfo.isEmpty
        ? url
        : null;
  }
}
