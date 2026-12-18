package platform

// InstallUpgradeBinaryForTest exposes copy logic for cross-platform simulated upgrade tests.
func InstallUpgradeBinaryForTest(source, dest string) error {
	return installUpgradeBinary(source, dest)
}
