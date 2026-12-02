import 'package:fl_clash/providers/providers.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import '../helpers/test_profiles.dart';

class _TestTailscaleEnabled extends TailscaleEnabled {
  _TestTailscaleEnabled(this.enabled);

  final bool enabled;

  @override
  Future<bool> build() async => enabled;
}

void main() {
  for (final enabled in [false, true]) {
    test(
      'without profiles, VPN control follows Tailscale enabled=$enabled',
      () async {
        final container = ProviderContainer(
          overrides: [
            profilesProvider.overrideWith(TestProfiles.new),
            tailscaleEnabledProvider.overrideWith(
              () => _TestTailscaleEnabled(enabled),
            ),
          ],
        );
        addTearDown(container.dispose);

        await container.read(tailscaleEnabledProvider.future);
        expect(container.read(vpnControlVisibleProvider), enabled);
      },
    );
  }
}
