#!/bin/sh
set -eu
test "$1 $2 $3 $4 $5 $6" = 'cloudformation describe-stacks --stack-name Main --region eu-west-1'
printf '{"Stacks":[{"StackId":"arn:aws:cloudformation:eu-west-1:123456789012:stack/Main/id","StackName":"Main","StackStatus":"%s"}]}\n' "${TEST_CDK_STACK_STATUS:-UPDATE_COMPLETE}"
