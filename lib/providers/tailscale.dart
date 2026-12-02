import 'package:fl_clash/common/common.dart';
import 'package:fl_clash/models/tailscale.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'app.dart';
import 'core.dart';
import 'database.dart';
import 'state.dart';

final tailscaleEnabledProvider = AsyncNotifierProvider<TailscaleEnabled, bool>(
  TailscaleEnabled.new,
);

class TailscaleEnabled extends AsyncNotifier<bool> {
  @override
  Future<bool> build() async {
    if (!system.isOhos || !ref.watch(initProvider)) return false;
    final status = await ref
        .watch(coreHandlerProvider)
        .manageTailscale(TailscaleAction.status);
    return status?.settings.enabled ?? false;
  }

  Future<TailscaleStatus?> configure(TailscaleSettings settings) async {
    final status = await ref
        .read(coreHandlerProvider)
        .manageTailscale(TailscaleAction.configure, settings: settings);
    if (ref.mounted && status != null) {
      ref.invalidateSelf();
    }
    return status;
  }
}

final vpnControlVisibleProvider = Provider<bool>((ref) {
  if (ref.watch(profilesProvider.select((profiles) => profiles.isNotEmpty))) {
    return true;
  }
  return (system.isOhos && ref.watch(isStartProvider)) ||
      (ref.watch(tailscaleEnabledProvider).value ?? false);
});
