import 'dart:async';

import 'package:fl_clash/common/common.dart';
import 'package:fl_clash/core/method.dart';
import 'package:fl_clash/enum/enum.dart';
import 'package:fl_clash/l10n/l10n.dart';
import 'package:fl_clash/models/tailscale.dart';
import 'package:fl_clash/plugins/app.dart';
import 'package:fl_clash/providers/providers.dart';
import 'package:fl_clash/widgets/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

class TailscaleView extends ConsumerStatefulWidget {
  const TailscaleView({super.key});

  @override
  ConsumerState<TailscaleView> createState() => _TailscaleViewState();
}

class _TailscaleViewState extends ConsumerState<TailscaleView>
    with WidgetsBindingObserver, ActivePollingMixin<TailscaleView> {
  static final _hostnamePattern = RegExp(
    r'^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$',
  );

  TailscaleStatus? _status;
  bool _busy = false;
  bool _unavailable = false;

  @override
  Duration get pollInterval => const Duration(seconds: 2);

  @override
  Future<void> poll(PollGuard isCurrent) async {
    if (_busy) return;
    try {
      final value = await ref
          .read(coreHandlerProvider)
          .manageTailscale(TailscaleAction.status);
      if (!isCurrent() || _busy) return;
      setState(() {
        _status = value;
        _unavailable = value == null;
      });
    } catch (_) {
      if (isCurrent() && !_busy) setState(() => _unavailable = true);
    }
  }

  Future<void> _request(
    TailscaleAction action, {
    TailscaleSettings? settings,
    String? authKey,
  }) async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      final value = settings == null
          ? await ref
                .read(coreHandlerProvider)
                .manageTailscale(action, authKey: authKey)
          : await ref
                .read(tailscaleEnabledProvider.notifier)
                .configure(settings);
      if (!mounted) return;
      if (action == TailscaleAction.configure && value == null) {
        context.showNotifier(context.appLocalizations.tailscaleRequestFailed);
      }
      if (value != null) setState(() => _status = value);
    } catch (error) {
      if (!mounted) return;
      final strings = context.appLocalizations;
      context.showNotifier(switch (error) {
        CoreMethodException(message: 'invalid_control_url') =>
          strings.tailscaleInvalidUrl,
        CoreMethodException(message: 'invalid_hostname') =>
          strings.tailscaleInvalidHostname,
        _ => strings.tailscaleRequestFailed,
      });
    } finally {
      if (mounted) {
        setState(() => _busy = false);
        restartPolling();
      }
    }
  }

  Future<void> _browserLogin(TailscaleStatus status) async {
    if (_busy) return;
    setState(() => _busy = true);
    final core = ref.read(coreHandlerProvider);
    try {
      var url = status.browserLogin;
      if (url == null) {
        await core.manageTailscale(TailscaleAction.login);
        final timer = Stopwatch()..start();
        while (mounted && timer.elapsed < const Duration(seconds: 12)) {
          final current = await core.manageTailscale(TailscaleAction.status);
          url = current?.browserLogin;
          if (url != null) break;
          await Future<void>.delayed(const Duration(seconds: 1));
        }
      }
      if (!mounted) return;
      if (url == null) {
        context.showNotifier(context.appLocalizations.tailscaleLoginPending);
      } else if (await app?.openTailscaleLogin(url) != true && mounted) {
        context.showNotifier(context.appLocalizations.tailscaleRequestFailed);
      }
    } catch (_) {
      if (mounted) {
        context.showNotifier(context.appLocalizations.tailscaleRequestFailed);
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
        restartPolling();
      }
    }
  }

  Future<void> _authKey() async {
    final strings = context.appLocalizations;
    final key = await showDialog<String>(
      context: context,
      builder: (context) => InputDialog(
        title: strings.tailscaleAuthKey,
        value: '',
        obscureText: true,
        maxLength: 1024,
        keyboardType: TextInputType.visiblePassword,
        validator: (value) =>
            (value?.trim().isEmpty ?? true) ? strings.tailscaleAuthKey : null,
      ),
    );
    if (mounted && key != null) {
      await _request(TailscaleAction.login, authKey: key.trim());
    }
  }

  Future<void> _logout() async {
    final strings = context.appLocalizations;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => CommonDialog(
        title: strings.tailscaleLogout,
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: Text(strings.cancel),
          ),
          TextButton(
            onPressed: () => Navigator.pop(context, true),
            child: Text(strings.tailscaleLogout),
          ),
        ],
        child: Text(strings.tailscaleLogoutDescription),
      ),
    );
    if (mounted && confirmed == true) await _request(TailscaleAction.logout);
  }

  Future<void> _editHostname(TailscaleStatus status) async {
    final strings = context.appLocalizations;
    final result = await showDialog<String>(
      context: context,
      builder: (context) => InputDialog(
        title: strings.tailscaleHostname,
        value: status.settings.hostname,
        hintText: status.defaultHostname,
        resetValue: '',
        maxLength: 63,
        singleLine: true,
        keyboardType: TextInputType.text,
        validator: (value) {
          final hostname = value?.trim() ?? '';
          return hostname.isEmpty || _hostnamePattern.hasMatch(hostname)
              ? null
              : strings.tailscaleInvalidHostname;
        },
      ),
    );
    if (!mounted ||
        result == null ||
        result.trim() == status.settings.hostname) {
      return;
    }
    await _request(
      TailscaleAction.configure,
      settings: status.settings.copyWith(hostname: result.trim()),
    );
  }

  String _connectionLabel(AppLocalizations strings, TailscaleStatus status) {
    return switch (status.state) {
      'Disabled' => strings.tailscaleDisabled,
      'NeedsLogin' => strings.tailscaleNeedsLogin,
      'NeedsMachineAuth' => strings.tailscaleNeedsApproval,
      'Running' => strings.tailscaleConnected,
      'PolicyConflict' => strings.tailscalePolicyConflict,
      'Error' => strings.tailscaleRequestFailed,
      _ => strings.tailscaleConnecting,
    };
  }

  @override
  Widget build(BuildContext context) {
    final strings = context.appLocalizations;
    final status = _status;
    final settings = status?.settings ?? const TailscaleSettings();
    final editable = status != null && !_unavailable && !_busy;
    return CommonScaffold(
      title: PageLabel.tailscale.label,
      body: ListView(
        padding: EdgeInsets.only(
          top: context.appBarInset,
          bottom: 20 + BottomInsetScope.of(context),
        ),
        children: [
          if (_busy) const LinearProgressIndicator(),
          ...generateSection(
            title: strings.tailscaleConnection,
            items: [
              ListItem.toggle(
                title: Text(strings.tailscaleEnable),
                subtitle: Text(
                  _unavailable
                      ? strings.tailscaleRequestFailed
                      : status == null
                      ? strings.tailscaleConnecting
                      : _connectionLabel(strings, status),
                ),
                value: settings.enabled,
                onChanged: editable
                    ? (value) => _request(
                        TailscaleAction.configure,
                        settings: settings.copyWith(enabled: value),
                      )
                    : null,
              ),
              if (status != null)
                ListItem(
                  title: Text(strings.tailscaleHostname),
                  subtitle: Text(status.configuredHostname),
                  onTap: editable ? () => _editHostname(status) : null,
                ),
              if (status != null &&
                  status.machineName.isNotEmpty &&
                  status.machineName != status.configuredHostname)
                ListItem(
                  title: Text(strings.tailscaleMachineName),
                  subtitle: Text(status.machineName),
                ),
              if (status != null && status.ips.isNotEmpty)
                ListItem(
                  title: Text(strings.tailscaleAddresses),
                  subtitle: Text(status.ips.join('\n')),
                ),
              if (status != null && status.magicDns.isNotEmpty)
                ListItem(
                  title: const Text('MagicDNS'),
                  subtitle: Text(status.magicDns),
                ),
              if (settings.enabled && status != null)
                ..._connectionActions(strings, status, editable),
            ],
          ),
          if (status != null)
            ...generateSection(
              title: strings.tailscaleRouting,
              items: [
                ListItem.input(
                  title: Text(strings.tailscaleControlServer),
                  subtitle: Text(
                    settings.controlUrl.isEmpty
                        ? strings.defaultText
                        : settings.controlUrl,
                  ),
                  dialogTitle: strings.tailscaleControlServer,
                  value: settings.controlUrl,
                  resetValue: '',
                  validator: (value) {
                    final text = value?.trim() ?? '';
                    if (text.isEmpty) return null;
                    final uri = Uri.tryParse(text);
                    return uri != null &&
                            uri.scheme == 'https' &&
                            uri.host.isNotEmpty &&
                            uri.userInfo.isEmpty &&
                            !uri.hasQuery &&
                            !uri.hasFragment
                        ? null
                        : strings.tailscaleInvalidUrl;
                  },
                  onChanged: (value) {
                    if (!editable || value == null) return;
                    unawaited(
                      _request(
                        TailscaleAction.configure,
                        settings: settings.copyWith(
                          controlUrl: value.trim(),
                          exitNode: '',
                        ),
                      ),
                    );
                  },
                ),
                ListItem.toggle(
                  title: Text(strings.tailscaleSubnetRoutes),
                  subtitle: Text(strings.tailscaleRouteModeHint),
                  value: settings.acceptRoutes,
                  onChanged: editable
                      ? (value) => _request(
                          TailscaleAction.configure,
                          settings: settings.copyWith(acceptRoutes: value),
                        )
                      : null,
                ),
                if (settings.enabled) _exitNodeRow(strings, status, editable),
              ],
            ),
          if (settings.enabled && status?.state == 'Running')
            ...generateSection(
              title: strings.tailscaleDevices,
              items: [
                if (status!.peers.isEmpty)
                  ListItem(title: Text(strings.tailscaleNoDevices)),
                for (final peer in status.peers)
                  ListItem(
                    title: Text(peer.name.isEmpty ? peer.dnsName : peer.name),
                    subtitle: Text(
                      [
                        if (peer.dnsName.isNotEmpty) peer.dnsName,
                        ...peer.ips,
                      ].join('\n'),
                    ),
                    trailing: Text(
                      peer.online
                          ? strings.tailscaleOnline
                          : strings.tailscaleOffline,
                    ),
                  ),
              ],
            ),
        ],
      ),
    );
  }

  List<Widget> _connectionActions(
    AppLocalizations strings,
    TailscaleStatus status,
    bool editable,
  ) {
    if (status.state == 'Running' || status.state == 'NeedsMachineAuth') {
      return [
        ListItem(
          title: Text(strings.tailscaleLogout),
          onTap: editable ? _logout : null,
        ),
      ];
    }
    if (status.state != 'NeedsLogin' && status.browserLogin == null) {
      return const [];
    }
    return [
      ListItem(
        title: Text(strings.tailscaleBrowserLogin),
        onTap: editable ? () => _browserLogin(status) : null,
      ),
      ListItem(
        title: Text(strings.tailscaleAuthKey),
        onTap: editable ? _authKey : null,
      ),
    ];
  }

  Widget _exitNodeRow(
    AppLocalizations strings,
    TailscaleStatus status,
    bool editable,
  ) {
    final selected = status.settings.exitNode;
    final nodes = <String, String>{
      '': strings.tailscaleNoExitNode,
      for (final peer in status.peers)
        if (peer.exitNode && peer.ips.isNotEmpty)
          (peer.ips.contains(selected) ? selected : peer.ips.first):
              peer.name.isEmpty ? peer.dnsName : peer.name,
    };
    if (selected.isNotEmpty) nodes.putIfAbsent(selected, () => selected);
    String label(String value) => nodes[value] ?? value;
    return ListItem<String>.options(
      title: Text(strings.tailscaleExitNode),
      subtitle: Text(
        selected.isNotEmpty && !status.exitNodeActive
            ? '${label(selected)} · ${strings.tailscaleOffline}\n${strings.tailscaleExitNodeHint}'
            : '${label(selected)}\n${strings.tailscaleExitNodeHint}',
      ),
      dialogTitle: strings.tailscaleExitNode,
      options: nodes.keys.toList(),
      value: selected,
      textBuilder: label,
      onChanged: (value) {
        if (!editable || value == null || value == selected) return;
        unawaited(
          _request(
            TailscaleAction.configure,
            settings: status.settings.copyWith(exitNode: value),
          ),
        );
      },
    );
  }
}
