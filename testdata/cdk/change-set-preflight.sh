if [ "$2" = --help ]; then
	printf '%s\n' '--method, -m'
	if [ "${TEST_CDK_LEGACY:-}" != 1 ]; then
		printf '%s\n' '--change-set-name'
	fi
	exit
fi
if [ "$1" = synth ]; then
	printf '%s' '{"artifacts":{"Main":{"type":"aws:cloudformation:stack","environment":"aws://123456789012/eu-west-1","properties":{"templateFile":"Main.json"}}}}' > "$6/manifest.json"
	exit
fi
