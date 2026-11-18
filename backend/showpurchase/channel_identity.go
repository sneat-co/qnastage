package showpurchase

// ChannelIdentity is provider-qualified. A display handle cannot establish
// identity across a rename or reassignment.
type ChannelIdentity struct{ Platform, ID string }

func (c ChannelIdentity) Valid() bool {
	return channelText(c.Platform) && channelText(c.ID) && (c.Platform != "youtube" || youtubeChannelID.MatchString(c.ID))
}
