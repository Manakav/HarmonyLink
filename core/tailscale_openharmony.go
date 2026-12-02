//go:build openharmony && with_gvisor && !no_tailscale

package main

func init() {
	initTailscale = restoreTailnet
	prepareTailscaleConfig = attachTailnet
	shutdownTailscale = stopTailnet
	manageTailscaleMethod = withArguments(func(params *tailnetRequest, response MethodResponse) {
		safeGo(response, func() {
			value, err := handleTailnet(*params)
			if err != nil {
				response.failure("tailscale_error", err.Error(), nil)
				return
			}
			response.success(value)
		})
	})
}
