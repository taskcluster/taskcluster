import React, { Component, Fragment } from 'react';
import { string } from 'prop-types';
import { withRouter } from 'react-router-dom';
import descriptions from 'virtual:reference-descriptions';
import Entry from './Entry';
import HeaderWithAnchor from '../components/HeaderWithAnchor';
import findRefDoc from '../../../utils/findRefDoc';

@withRouter
export default class ExchangesReference extends Component {
  static propTypes = {
    // the service name to document
    serviceName: string.isRequired,
    // the version of that service to document
    apiVersion: string.isRequired,
  };

  render() {
    const { serviceName, apiVersion } = this.props;
    const { filename, ref, version } = findRefDoc({
      type: 'exchanges',
      serviceName,
      apiVersion,
    });

    if (version !== 0) {
      throw new Error(`Reference document version ${version} not supported`);
    }

    const Description = descriptions[filename];

    const topicExchangeEntries = ref.entries?.filter(
      ({ type }) => type === 'topic-exchange'
    );

    return (
      <div>
        {ref.title && <HeaderWithAnchor>{ref.title}</HeaderWithAnchor>}
        {Description && <Description />}
        {topicExchangeEntries && Boolean(topicExchangeEntries.length) && (
          <Fragment>
            <HeaderWithAnchor type="h3">Exchanges</HeaderWithAnchor>
            {topicExchangeEntries.map(entry => (
              <Entry
                key={entry.name}
                type="topic-exchange"
                entry={entry}
                exchangePrefix={ref.exchangePrefix}
                serviceName={ref.serviceName}
              />
            ))}
          </Fragment>
        )}
      </div>
    );
  }
}
